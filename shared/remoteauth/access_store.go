package remoteauth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/filelock"
	"github.com/anytty/anytty/shared/securefs"
)

const (
	accessStoreFile             = "remote_client_access.json"
	accessStoreLockFile         = "remote_client_access.lock"
	accessStoreVersion          = 5
	accessStateSignatureDomain  = "anytty.remoteauth.access-state.v3"
	pairingReceiptDomain        = "anytty.remoteauth.pairing-receipt.v1"
	defaultDeliveryGrace        = 24 * time.Hour
	expiredTicketRetention      = 24 * time.Hour
	expiredGrantRecordRetention = 30 * 24 * time.Hour
)

// PairingExchangeResult 是 daemon 已原子持久化的 ticket redemption 结果。
// Grant 与 DeliveryReceipt 在相同 ticket/ClientAccessIdentity 的 delivery grace 重试中必须逐字节稳定；只有 Grant 会进入后续 capability handshake。
type PairingExchangeResult struct {
	TicketID              string
	Bundle                []byte
	Grant                 string
	GrantID               string
	DeliveryReceipt       string
	SubjectKeyFingerprint string
	Policy                AccessPolicy
	ExpiresAt             time.Time
	CloudRouteGrant       []byte
	CloudEdgeLocator      []byte
	// AccountRoute is only populated by IssuePersistentGrantForProduct. It is a
	// public projection for the D2d client adapter; ordinary pairing leaves it nil.
	AccountRoute *remoteauthpb.AccountRouteProjection
}

// ClientAccessRecord 是 local owner 或 ManageClientAccess session 可读取的脱敏授权投影。
// 它不包含 grant body、ticket、public key bytes 或 private material；RevokedAt 为零表示当前未撤销。
type ClientAccessRecord struct {
	GrantID               string
	RevocationID          string
	SubjectKeyFingerprint string
	AccessLabel           string
	ClientLabel           string
	Policy                AccessPolicy
	IssuedAt              time.Time
	ExpiresAt             time.Time
	RevokedAt             time.Time
}

// AccessStoreOptions 只为 deterministic harness 注入时间与随机源。
// 生产调用保持零值，使用 UTC 当前时间和 crypto/rand；这些选项不允许来自 Cloud 或远端请求。
type AccessStoreOptions struct {
	Now    func() time.Time
	Random io.Reader
}

// AccessStore 是 owning daemon 的 PairingTicket 摘要、客户端 key 绑定、grant claims、delivery receipt 摘要与撤销唯一持久真值。
// 一个 state 目录只允许一个进程 owner；普通 capability 验证只读内存且不写磁盘，低频 mutation 才批量 compact 并原子替换签名 state。
type AccessStore struct {
	mu                           sync.RWMutex
	pairingClaimsMu              sync.Mutex
	path                         string
	identity                     Identity
	tickets                      map[string]storedPairingTicket
	grants                       map[string]storedAccessGrant
	ephemeralGrants              map[string]storedAccessGrant
	pairingClaims                map[[sha256.Size]byte]storedPairingClaim
	now                          func() time.Time
	random                       io.Reader
	owner                        *filelock.Lock
	writeFile                    func(string, []byte) error
	closed                       bool
	accessProjectionRevision     uint64
	changes                      chan struct{}
	managedRouteGrantIssuer      func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error)
	managedAccountRouteIssuer    func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error)
	accountRouteProjector        func() ([]*remoteauthpb.EndpointRouteConfigV1, error)
	managedPairingBootstrapIssue func() (*remoteauthpb.PairingManagedRouteSeed, error)
	clientGrants                 map[string]map[string]struct{}
}

// AccessSnapshot 是不取得 daemon mutation owner lock 的只读撤销快照。
// 它只供离线诊断和测试验证已签名 state；生产 remote ingress 必须持有 AccessStore，不能用 snapshot 代替 owner。
type AccessSnapshot struct {
	grants map[string]storedAccessGrant
}

type storedAccessState struct {
	Version                  uint32                         `json:"version"`
	IssuerDeviceID           string                         `json:"issuer_device_id"`
	IssuerFingerprint        string                         `json:"issuer_fingerprint"`
	Tickets                  map[string]storedPairingTicket `json:"tickets"`
	Grants                   map[string]storedAccessGrant   `json:"grants"`
	StateSignature           string                         `json:"state_signature"`
	AccessProjectionRevision uint64                         `json:"access_projection_revision"`
}

type storedPairingTicket struct {
	Claims                 PairingTicketClaims `json:"claims"`
	TicketDigest           string              `json:"ticket_digest"`
	SubjectKeyFingerprint  string              `json:"subject_key_fingerprint,omitempty"`
	ClientLabel            string              `json:"client_label,omitempty"`
	GrantID                string              `json:"grant_id,omitempty"`
	ResultGrantDigest      string              `json:"result_grant_digest,omitempty"`
	DeliveryReceiptDigest  string              `json:"delivery_receipt_digest,omitempty"`
	RedeemedAt             time.Time           `json:"redeemed_at,omitempty"`
	DeliveryGraceUntil     time.Time           `json:"delivery_grace_until,omitempty"`
	CloudRouteGrantDigest  string              `json:"cloud_route_grant_digest,omitempty"`
	CloudEdgeLocatorDigest string              `json:"cloud_edge_locator_digest,omitempty"`
	AccessLabel            string              `json:"access_label,omitempty"`
	Ephemeral              bool                `json:"ephemeral,omitempty"`
}

type storedAccessGrant struct {
	Claims           Claims    `json:"claims"`
	ClientLabel      string    `json:"client_label,omitempty"`
	RevokedAt        time.Time `json:"revoked_at,omitempty"`
	CloudRouteGrant  []byte    `json:"cloud_route_grant,omitempty"`
	CloudEdgeLocator []byte    `json:"cloud_edge_locator,omitempty"`
	// AccountRoute is deterministic AccountRouteProjection proto bytes. An empty
	// value keeps legacy v5 records byte-compatible.
	AccountRoute []byte `json:"account_route,omitempty"`
	AccessLabel  string `json:"access_label,omitempty"`
}

// LoadAccessStore 加载或创建 daemon-local client access store，并取得该目录的唯一进程 owner lock。
// 第二个 daemon、损坏 state、签名错误或 issuer identity 不一致必须阻止 remote ingress，不能按空 store 或独立 revocation set 继续运行。
func LoadAccessStore(dir string, identity Identity, options AccessStoreOptions) (*AccessStore, error) {
	if err := identity.Validate(); err != nil {
		return nil, fmt.Errorf("load client access store: %w", err)
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("client access store requires directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create client access directory: %w", err)
	}
	if err := securefs.SecureDirectory(dir); err != nil {
		return nil, fmt.Errorf("secure client access directory: %w", err)
	}
	owner, err := filelock.Acquire(filepath.Join(dir, accessStoreLockFile), true)
	if err != nil {
		return nil, fmt.Errorf("acquire client access owner lock: %w", err)
	}
	store := &AccessStore{
		path: filepath.Join(dir, accessStoreFile), identity: identity, owner: owner,
		tickets: map[string]storedPairingTicket{}, grants: map[string]storedAccessGrant{}, ephemeralGrants: map[string]storedAccessGrant{}, pairingClaims: map[[sha256.Size]byte]storedPairingClaim{}, changes: make(chan struct{}, 1), clientGrants: make(map[string]map[string]struct{}),
		now: options.Now, random: options.Random, writeFile: writePrivateFile,
	}
	if store.now == nil {
		store.now = func() time.Time { return time.Now().UTC() }
	}
	if store.random == nil {
		store.random = rand.Reader
	}
	state, found, err := loadStoredAccessState(store.path, identity)
	if err != nil {
		_ = owner.Close()
		return nil, err
	}
	if found {
		store.tickets = state.Tickets
		store.grants = state.Grants
		store.accessProjectionRevision = state.AccessProjectionRevision
		store.rebuildClientGrantIndexLocked()
		if err := store.validateLoadedState(); err != nil {
			_ = owner.Close()
			return nil, err
		}
		if err := securefs.SecureFile(store.path); err != nil {
			_ = owner.Close()
			return nil, fmt.Errorf("secure client access store: %w", err)
		}
	}
	return store, nil
}

// ConfigureManagedRouteGrantIssuer 安装 daemon Cloud owner 的可选 grant issuer。
// issuer 只在 PairingExchange 原子事务内调用，必须返回 DeviceIdentity 签名的 Cloud Proto bytes；重复配置会失败。
func (store *AccessStore) ConfigureManagedRouteGrantIssuer(issuer func(ed25519.PublicKey, uint32, time.Time, time.Time) ([]byte, []byte, error)) error {
	if store == nil || issuer == nil {
		return errors.New("managed Route grant issuer is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return err
	}
	if store.managedRouteGrantIssuer != nil {
		return errors.New("managed Route grant issuer is already configured")
	}
	store.managedRouteGrantIssuer = issuer
	return nil
}

// ConfigureManagedPairingBootstrapIssuer 安装紧凑 Cloud pairing 入口投影。
// issuer 只能返回公开 Edge 入口与 CA pin，不能读取 claim 或签发 bearer grant。
func (store *AccessStore) ConfigureManagedPairingBootstrapIssuer(issuer func() (*remoteauthpb.PairingManagedRouteSeed, error)) error {
	if store == nil || issuer == nil {
		return errors.New("managed pairing bootstrap issuer is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return err
	}
	if store.managedPairingBootstrapIssue != nil {
		return errors.New("managed pairing bootstrap issuer is already configured")
	}
	store.managedPairingBootstrapIssue = issuer
	return nil
}

// ConfigureManagedAccountRouteIssuer installs the Cloud route material issuer used
// by AccountOpen. It signs the same CloudRouteGrant/EdgeLocator pair as pairing,
// but must not require an active Edge connection: quota-limited Cloud degrades the
// Cloud route only. The issuer is cleared by DisableManagedCloudRoute.
func (store *AccessStore) ConfigureManagedAccountRouteIssuer(issuer func(clientPublicKey ed25519.PublicKey, product uint32, issuedAt, expiresAt time.Time) (cloudRouteGrant, cloudEdgeLocator []byte, err error)) error {
	if store == nil || issuer == nil {
		return errors.New("managed account Route grant issuer is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return err
	}
	if store.managedAccountRouteIssuer != nil {
		return errors.New("managed account Route grant issuer is already configured")
	}
	store.managedAccountRouteIssuer = issuer
	return nil
}

// ConfigureAccountRouteProjector installs the optional Direct/LAN route projector
// used by AccountOpen. It must only return routes for a listener that is currently
// accepting connections; returning no routes keeps Local-First AccountOpen valid.
func (store *AccessStore) ConfigureAccountRouteProjector(projector func() ([]*remoteauthpb.EndpointRouteConfigV1, error)) error {
	if store == nil || projector == nil {
		return errors.New("account Route projector is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return err
	}
	if store.accountRouteProjector != nil {
		return errors.New("account Route projector is already configured")
	}
	store.accountRouteProjector = projector
	return nil
}

// DisableManagedCloudRoute removes the current Cloud-only pairing, route and
// account material issuers. Direct and SSH grants remain owned by the same
// AccessStore; the Direct/LAN account route projector is independent of Cloud.
func (store *AccessStore) DisableManagedCloudRoute() error {
	if store == nil {
		return errors.New("client access store is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return err
	}
	store.managedRouteGrantIssuer = nil
	store.managedAccountRouteIssuer = nil
	store.managedPairingBootstrapIssue = nil
	return nil
}

// AccessProjectionRevision 返回 grant 管理投影的持久单调 revision。
// pairing ticket 本身不改变该 revision；grant 新增、撤销或 retention 清理才推进。
func (store *AccessStore) AccessProjectionRevision() uint64 {
	if store == nil {
		return 0
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if store.closed {
		return 0
	}
	return store.accessProjectionRevision
}

// AccessChanges 返回 grant 管理投影的有界变更通知。
// 通知可以合并；consumer 每次必须重新读取完整 projection 与 revision。
func (store *AccessStore) AccessChanges() <-chan struct{} {
	if store == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return store.changes
}

// LoadAccessSnapshot 验证并读取 daemon-local state 的只读撤销快照，不竞争 mutation owner lock。
// snapshot 不提供 pairing、签发、撤销或 core ingress；文件缺失表示空快照，state 损坏仍 fail closed。
func LoadAccessSnapshot(dir string, identity Identity) (*AccessSnapshot, error) {
	if err := identity.Validate(); err != nil {
		return nil, fmt.Errorf("load client access snapshot: %w", err)
	}
	state, found, err := loadStoredAccessState(filepath.Join(strings.TrimSpace(dir), accessStoreFile), identity)
	if err != nil {
		return nil, err
	}
	if !found {
		return &AccessSnapshot{grants: map[string]storedAccessGrant{}}, nil
	}
	store := &AccessStore{identity: identity, tickets: state.Tickets, grants: state.Grants, accessProjectionRevision: state.AccessProjectionRevision}
	if err := store.validateLoadedState(); err != nil {
		return nil, err
	}
	return &AccessSnapshot{grants: cloneGrantRecords(state.Grants)}, nil
}

// Close 释放 AccessStore 的唯一进程 owner lock。
// close 后所有验证均 fail closed，mutation 返回错误；daemon 必须在 listener 与 remote session 全部停止后调用。
func (store *AccessStore) Close() error {
	if store == nil {
		return nil
	}
	store.mu.Lock()
	if store.closed {
		store.mu.Unlock()
		return nil
	}
	store.closed = true
	store.pairingClaimsMu.Lock()
	clear(store.pairingClaims)
	store.pairingClaimsMu.Unlock()
	clear(store.ephemeralGrants)
	store.rebuildClientGrantIndexLocked()
	owner := store.owner
	store.owner = nil
	store.mu.Unlock()
	return owner.Close()
}

// Available 返回当前 AccessStore 是否仍持有 daemon-local mutation owner lock。
// remote ingress 只可在 true 时发送 DeviceHello；false 表示 daemon 正在关闭或 owner truth 已丢失，必须在协议开始前 fail closed。
func (store *AccessStore) Available() bool {
	if store == nil {
		return false
	}
	store.mu.RLock()
	available := !store.closed && store.owner != nil
	store.mu.RUnlock()
	return available
}

// IssuePairingBundle 原子登记并返回一个短期一次性 PairingTicket bootstrap。
// 持久 state 只保存 canonical bundle digest 与 claims；签发成功前 bundle 不对调用方可见，持久化失败不会留下可兑换记录。
func (store *AccessStore) IssuePairingBundle(options PairingIssueOptions) (*PairingBundle, PairingTicketClaims, error) {
	if store == nil {
		return nil, PairingTicketClaims{}, fmt.Errorf("client access store is nil")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return nil, PairingTicketClaims{}, err
	}
	if options.Now.IsZero() {
		options.Now = store.now().UTC()
	}
	if options.Random == nil {
		options.Random = store.random
	}
	bundle, claims, err := issuePairingBundle(store.identity, options)
	if err != nil {
		return nil, PairingTicketClaims{}, err
	}
	payload, err := EncodePairingBundle(bundle)
	if err != nil {
		return nil, PairingTicketClaims{}, err
	}
	if err := store.persistPairingBundleLocked(payload, claims, options.AccessLabel, options.Now.UTC()); err != nil {
		return nil, PairingTicketClaims{}, err
	}
	return bundle, claims, nil
}

func (store *AccessStore) persistPairingBundleLocked(payload []byte, claims PairingTicketClaims, accessLabel string, now time.Time) error {
	accessLabel, err := normalizePairingLabel(accessLabel, "pairing access label")
	if err != nil {
		return err
	}
	if _, exists := store.tickets[claims.TicketID]; exists {
		return fmt.Errorf("pairing ticket id collision")
	}
	oldTickets, oldGrants := cloneTicketRecords(store.tickets), cloneGrantRecords(store.grants)
	oldRevision := store.accessProjectionRevision
	if store.compactLocked(now.UTC()) {
		store.accessProjectionRevision++
	}
	store.tickets[claims.TicketID] = storedPairingTicket{Claims: claims, TicketDigest: payloadDigest(payload), AccessLabel: accessLabel}
	if err := store.persistLocked(); err != nil {
		if !privateFileWritePublished(err) {
			store.tickets, store.grants, store.accessProjectionRevision = oldTickets, oldGrants, oldRevision
		}
		return err
	}
	if store.accessProjectionRevision != oldRevision {
		store.notifyAccessChangedLocked()
	}
	return nil
}

// RedeemPairingBundle 原子消费 canonical bootstrap、绑定 client public key、签发 CapabilityGrant v2 并保存稳定结果摘要。
// 相同 bundle 与同 key 只在短 delivery grace 内重建原结果且不写磁盘；不同 key、错误 issuer、过期 ticket 或持久化失败全部 fail closed。
func (store *AccessStore) RedeemPairingBundle(payload []byte, clientPublicKey ed25519.PublicKey, clientLabel string, now time.Time) (PairingExchangeResult, error) {
	return store.redeemPairingBundle(payload, clientPublicKey, clientLabel, 0, now)
}

// RedeemPairingBundleForProduct 在普通 capability 原子事务中一并保存可选 CloudRouteGrant。
// shared remoteauth 不解释 Cloud schema，只把 Proto ClientProduct 数值交给 daemon Cloud owner。
func (store *AccessStore) RedeemPairingBundleForProduct(payload []byte, clientPublicKey ed25519.PublicKey, clientLabel string, product uint32, now time.Time) (PairingExchangeResult, error) {
	return store.redeemPairingBundle(payload, clientPublicKey, clientLabel, product, now)
}

func (store *AccessStore) redeemPairingBundle(payload []byte, clientPublicKey ed25519.PublicKey, clientLabel string, product uint32, now time.Time) (PairingExchangeResult, error) {
	if store == nil {
		return PairingExchangeResult{}, fmt.Errorf("client access store is nil")
	}
	if len(clientPublicKey) != ed25519.PublicKeySize {
		return PairingExchangeResult{}, fmt.Errorf("%w: client public key is invalid", ErrPairingTicketMalformed)
	}
	if now.IsZero() {
		now = store.now().UTC()
	} else {
		now = now.UTC()
	}
	clientLabel, err := normalizePairingLabel(clientLabel, "pairing client label")
	if err != nil {
		return PairingExchangeResult{}, err
	}
	bundle, claims, err := ParsePairingBundleForExchange(payload)
	if err != nil {
		return PairingExchangeResult{}, err
	}
	if claims.IssuerDeviceID != store.identity.DeviceID ||
		subtle.ConstantTimeCompare([]byte(bundle.GetIdentity().GetDeviceFingerprint()), []byte(store.identity.Fingerprint)) != 1 {
		return PairingExchangeResult{}, ErrGrantFingerprintMismatch
	}
	canonicalPayload, err := EncodePairingBundle(bundle)
	if err != nil {
		return PairingExchangeResult{}, err
	}
	ticketDigest := payloadDigest(canonicalPayload)
	subjectFingerprint := Fingerprint(clientPublicKey)
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return PairingExchangeResult{}, err
	}
	record, ok := store.tickets[claims.TicketID]
	if !ok || subtle.ConstantTimeCompare([]byte(record.TicketDigest), []byte(ticketDigest)) != 1 {
		return PairingExchangeResult{}, ErrPairingTicketMalformed
	}
	if record.GrantID != "" {
		if record.SubjectKeyFingerprint != subjectFingerprint {
			return PairingExchangeResult{}, ErrPairingTicketConsumed
		}
		if record.DeliveryGraceUntil.IsZero() || !now.Before(record.DeliveryGraceUntil) {
			return PairingExchangeResult{}, ErrPairingTicketConsumed
		}
		return store.pairingResultFromStored(record)
	}
	if err := validatePairingTicketTime(claims, now); err != nil {
		return PairingExchangeResult{}, err
	}
	grantID, err := randomIdentifier(store.random, "grant-")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate bound grant id: %w", err)
	}
	if _, exists := store.grants[grantID]; exists {
		return PairingExchangeResult{}, fmt.Errorf("bound grant id collision")
	}
	grantNonce, err := randomIdentifier(store.random, "")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate bound grant nonce: %w", err)
	}
	grantClaims := normalizeClaims(Claims{
		Version: 3, GrantID: grantID, IssuerDeviceID: store.identity.DeviceID, IssuerDeviceFingerprint: store.identity.Fingerprint,
		SubjectKeyFingerprint: subjectFingerprint, Policy: claims.Policy, IssuedAt: now,
		NotBefore: now.Add(-ClockSkewTolerance), ExpiresAt: grantExpiryForLifetime(now, time.Duration(claims.GrantLifetimeSeconds)*time.Second),
		RevocationID: grantID, Nonce: grantNonce,
	})
	boundGrant, err := Issue(store.identity.PrivateKey, grantClaims)
	if err != nil {
		return PairingExchangeResult{}, err
	}
	if grantClaims.Policy.Mode == GrantModeEphemeral {
		updatedTicket := record
		updatedTicket.SubjectKeyFingerprint = subjectFingerprint
		updatedTicket.ClientLabel = clientLabel
		updatedTicket.GrantID = grantID
		updatedTicket.ResultGrantDigest = payloadDigest([]byte(boundGrant))
		updatedTicket.RedeemedAt = now
		updatedTicket.DeliveryGraceUntil = now.Add(defaultDeliveryGrace)
		updatedTicket.Ephemeral = true
		oldTickets := cloneTicketRecords(store.tickets)
		oldRevision := store.accessProjectionRevision
		store.tickets[claims.TicketID] = updatedTicket
		store.ephemeralGrants[grantID] = storedAccessGrant{Claims: grantClaims, ClientLabel: clientLabel, AccessLabel: record.AccessLabel}
		store.indexGrantLocked(subjectFingerprint, grantID)
		store.accessProjectionRevision++
		if err := store.persistLocked(); err != nil {
			if !privateFileWritePublished(err) {
				store.tickets = oldTickets
				store.accessProjectionRevision = oldRevision
				delete(store.ephemeralGrants, grantID)
				store.rebuildClientGrantIndexLocked()
			}
			return PairingExchangeResult{}, err
		}
		store.notifyAccessChangedLocked()
		return PairingExchangeResult{
			TicketID: claims.TicketID, Grant: boundGrant, GrantID: grantID, SubjectKeyFingerprint: subjectFingerprint,
			Policy: grantClaims.Policy, ExpiresAt: grantClaims.ExpiresAt,
		}, nil
	}
	receipt := pairingDeliveryReceipt(store.identity.PrivateKey, claims.TicketID, subjectFingerprint, grantID)
	var cloudRouteGrant, cloudEdgeLocator []byte
	hasManagedRoute := pairingBundleHasManagedRoute(bundle)
	if hasManagedRoute {
		if store.managedRouteGrantIssuer == nil {
			return PairingExchangeResult{}, errors.New("managed Route grant issuer is unavailable")
		}
		cloudRouteGrant, cloudEdgeLocator, err = store.managedRouteGrantIssuer(append(ed25519.PublicKey(nil), clientPublicKey...), product, now, grantClaims.ExpiresAt)
		if err != nil {
			return PairingExchangeResult{}, fmt.Errorf("issue managed Route grant: %w", err)
		}
		if len(cloudRouteGrant) == 0 || len(cloudEdgeLocator) == 0 {
			return PairingExchangeResult{}, errors.New("managed Route grant issuer returned incomplete route material")
		}
	}
	updatedTicket := record
	updatedTicket.SubjectKeyFingerprint = subjectFingerprint
	updatedTicket.ClientLabel = clientLabel
	updatedTicket.GrantID = grantID
	updatedTicket.ResultGrantDigest = payloadDigest([]byte(boundGrant))
	updatedTicket.DeliveryReceiptDigest = payloadDigest([]byte(receipt))
	updatedTicket.RedeemedAt = now
	updatedTicket.DeliveryGraceUntil = now.Add(defaultDeliveryGrace)
	if len(cloudRouteGrant) != 0 {
		updatedTicket.CloudRouteGrantDigest = payloadDigest(cloudRouteGrant)
		updatedTicket.CloudEdgeLocatorDigest = payloadDigest(cloudEdgeLocator)
	}
	grantRecord := storedAccessGrant{Claims: grantClaims, ClientLabel: clientLabel, CloudRouteGrant: append([]byte(nil), cloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), cloudEdgeLocator...), AccessLabel: record.AccessLabel}
	oldTickets, oldGrants := cloneTicketRecords(store.tickets), cloneGrantRecords(store.grants)
	oldRevision := store.accessProjectionRevision
	store.compactLocked(now)
	store.tickets[claims.TicketID] = updatedTicket
	store.grants[grantID] = grantRecord
	store.indexGrantLocked(subjectFingerprint, grantID)
	store.accessProjectionRevision++
	if err := store.persistLocked(); err != nil {
		if !privateFileWritePublished(err) {
			store.tickets, store.grants, store.accessProjectionRevision = oldTickets, oldGrants, oldRevision
			store.rebuildClientGrantIndexLocked()
		}
		return PairingExchangeResult{}, err
	}
	store.notifyAccessChangedLocked()
	return PairingExchangeResult{
		TicketID: claims.TicketID, Grant: boundGrant, GrantID: grantID, DeliveryReceipt: receipt,
		SubjectKeyFingerprint: subjectFingerprint, Policy: grantClaims.Policy, ExpiresAt: grantClaims.ExpiresAt, CloudRouteGrant: append([]byte(nil), cloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), cloudEdgeLocator...),
	}, nil
}

// IssueEphemeralGrant creates an in-memory, single-session assistance grant.
// It is deliberately never persisted: daemon restart destroys every ephemeral grant.
func (store *AccessStore) IssueEphemeralGrant(clientPublicKey ed25519.PublicKey, clientLabel string, policy AccessPolicy, lifetime time.Duration, now time.Time) (PairingExchangeResult, error) {
	if store == nil {
		return PairingExchangeResult{}, fmt.Errorf("client access store is nil")
	}
	if len(clientPublicKey) != ed25519.PublicKeySize {
		return PairingExchangeResult{}, fmt.Errorf("%w: client public key is invalid", ErrGrantMalformed)
	}
	if policy.Mode != GrantModeEphemeral {
		return PairingExchangeResult{}, fmt.Errorf("%w: ephemeral grant requires ephemeral policy", ErrGrantPolicyInvalid)
	}
	if policy.Origin == "" {
		policy.Origin = GrantOriginAssistCode
	}
	if err := policy.Validate(); err != nil {
		return PairingExchangeResult{}, err
	}
	clientLabel, err := normalizePairingLabel(clientLabel, "assist client label")
	if err != nil {
		return PairingExchangeResult{}, err
	}
	if now.IsZero() {
		now = store.now().UTC()
	} else {
		now = now.UTC()
	}
	if lifetime <= 0 {
		lifetime = 10 * time.Minute
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return PairingExchangeResult{}, err
	}
	grantID, err := randomIdentifier(store.random, "grant-")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate ephemeral grant id: %w", err)
	}
	nonce, err := randomIdentifier(store.random, "")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate ephemeral grant nonce: %w", err)
	}
	claims := normalizeClaims(Claims{
		Version: 3, GrantID: grantID, IssuerDeviceID: store.identity.DeviceID, IssuerDeviceFingerprint: store.identity.Fingerprint,
		SubjectKeyFingerprint: Fingerprint(clientPublicKey), Policy: policy, IssuedAt: now,
		NotBefore: now.Add(-ClockSkewTolerance), ExpiresAt: now.Add(lifetime), RevocationID: grantID, Nonce: nonce,
	})
	boundGrant, err := Issue(store.identity.PrivateKey, claims)
	if err != nil {
		return PairingExchangeResult{}, err
	}
	store.ephemeralGrants[grantID] = storedAccessGrant{Claims: claims, ClientLabel: clientLabel}
	store.indexGrantLocked(claims.SubjectKeyFingerprint, grantID)
	return PairingExchangeResult{
		Grant: boundGrant, GrantID: grantID, SubjectKeyFingerprint: claims.SubjectKeyFingerprint,
		Policy: claims.Policy, ExpiresAt: claims.ExpiresAt,
	}, nil
}

// IssuePersistentGrant creates and persists a client-bound persistent grant
// without a pairing ticket. It is used only after a daemon has verified a
// Controller account-device attestation for the same account.
// It deliberately never attaches route material; AccountOpen uses the
// product-aware variant below.
func (store *AccessStore) IssuePersistentGrant(clientPublicKey ed25519.PublicKey, clientLabel string, policy AccessPolicy, lifetime time.Duration, now time.Time) (PairingExchangeResult, error) {
	return store.issuePersistentGrant(clientPublicKey, clientLabel, policy, lifetime, 0, now, false)
}

// IssuePersistentGrantForProduct persists the same client-bound persistent grant
// and additionally projects available Cloud and Direct/LAN route material for the
// D2d client adapter. Cloud material is best-effort: a missing quota-limited
// Cloud runtime must never fail local grant issuance. If a configured issuer
// returns structurally incomplete material, the whole grant fails closed.
func (store *AccessStore) IssuePersistentGrantForProduct(clientPublicKey ed25519.PublicKey, clientLabel string, policy AccessPolicy, lifetime time.Duration, product uint32, now time.Time) (PairingExchangeResult, error) {
	return store.issuePersistentGrant(clientPublicKey, clientLabel, policy, lifetime, product, now, true)
}

func (store *AccessStore) issuePersistentGrant(clientPublicKey ed25519.PublicKey, clientLabel string, policy AccessPolicy, lifetime time.Duration, product uint32, now time.Time, withRoutes bool) (PairingExchangeResult, error) {
	if store == nil {
		return PairingExchangeResult{}, fmt.Errorf("client access store is nil")
	}
	if len(clientPublicKey) != ed25519.PublicKeySize {
		return PairingExchangeResult{}, fmt.Errorf("%w: client public key is invalid", ErrGrantMalformed)
	}
	if policy.Mode != GrantModePersistent {
		return PairingExchangeResult{}, fmt.Errorf("%w: persistent grant requires persistent policy", ErrGrantPolicyInvalid)
	}
	if policy.Origin == "" {
		policy.Origin = GrantOriginAccountAttested
	}
	if err := policy.Validate(); err != nil {
		return PairingExchangeResult{}, err
	}
	clientLabel, err := normalizePairingLabel(clientLabel, "account client label")
	if err != nil {
		return PairingExchangeResult{}, err
	}
	if now.IsZero() {
		now = store.now().UTC()
	} else {
		now = now.UTC()
	}
	if lifetime <= 0 {
		lifetime = 90 * 24 * time.Hour
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return PairingExchangeResult{}, err
	}
	grantID, err := randomIdentifier(store.random, "grant-")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate account grant id: %w", err)
	}
	if _, exists := store.grants[grantID]; exists {
		return PairingExchangeResult{}, fmt.Errorf("account grant id collision")
	}
	nonce, err := randomIdentifier(store.random, "")
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("generate account grant nonce: %w", err)
	}
	claims := normalizeClaims(Claims{
		Version: 3, GrantID: grantID, IssuerDeviceID: store.identity.DeviceID, IssuerDeviceFingerprint: store.identity.Fingerprint,
		SubjectKeyFingerprint: Fingerprint(clientPublicKey), Policy: policy, IssuedAt: now,
		NotBefore: now.Add(-ClockSkewTolerance), ExpiresAt: grantExpiryForLifetime(now, lifetime),
		RevocationID: grantID, Nonce: nonce,
	})
	boundGrant, err := Issue(store.identity.PrivateKey, claims)
	if err != nil {
		return PairingExchangeResult{}, err
	}
	var cloudRouteGrant, cloudEdgeLocator []byte
	var projection *remoteauthpb.AccountRouteProjection
	var accountRoutePayload []byte
	if withRoutes {
		cloudRouteGrant, cloudEdgeLocator, projection, err = store.issueAccountRouteMaterialLocked(clientPublicKey, clientLabel, product, now, claims.ExpiresAt)
		if err != nil {
			return PairingExchangeResult{}, err
		}
		accountRoutePayload, err = encodeAccountRouteProjection(projection)
		if err != nil {
			return PairingExchangeResult{}, err
		}
	}
	oldGrants := cloneGrantRecords(store.grants)
	oldRevision := store.accessProjectionRevision
	store.grants[grantID] = storedAccessGrant{
		Claims: claims, ClientLabel: clientLabel,
		CloudRouteGrant: append([]byte(nil), cloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), cloudEdgeLocator...),
		AccountRoute: append([]byte(nil), accountRoutePayload...),
	}
	store.indexGrantLocked(claims.SubjectKeyFingerprint, grantID)
	store.accessProjectionRevision++
	if err := store.persistLocked(); err != nil {
		if !privateFileWritePublished(err) {
			store.grants = oldGrants
			store.accessProjectionRevision = oldRevision
			store.rebuildClientGrantIndexLocked()
		}
		return PairingExchangeResult{}, err
	}
	store.notifyAccessChangedLocked()
	return PairingExchangeResult{
		Grant: boundGrant, GrantID: grantID, SubjectKeyFingerprint: claims.SubjectKeyFingerprint,
		Policy: claims.Policy, ExpiresAt: claims.ExpiresAt,
		CloudRouteGrant: append([]byte(nil), cloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), cloudEdgeLocator...),
		AccountRoute: projection,
	}, nil
}

// issueAccountRouteMaterialLocked assembles the AccountOpen route projection.
// The caller already holds store.mu. Cloud errors degrade to no Cloud route;
// partial material from a configured Cloud issuer fails closed.
func (store *AccessStore) issueAccountRouteMaterialLocked(clientPublicKey ed25519.PublicKey, clientLabel string, product uint32, issuedAt, expiresAt time.Time) ([]byte, []byte, *remoteauthpb.AccountRouteProjection, error) {
	var cloudRouteGrant, cloudEdgeLocator []byte
	routes := make([]*remoteauthpb.EndpointRouteConfigV1, 0, 2)
	if store.managedAccountRouteIssuer != nil && validClientProduct(product) {
		grant, locator, err := store.managedAccountRouteIssuer(append(ed25519.PublicKey(nil), clientPublicKey...), product, issuedAt, expiresAt)
		if err == nil {
			if (len(grant) == 0) != (len(locator) == 0) {
				return nil, nil, nil, errors.New("account Route grant issuer returned incomplete route material")
			}
			if len(grant) != 0 {
				cloudRouteGrant = append([]byte(nil), grant...)
				cloudEdgeLocator = append([]byte(nil), locator...)
			}
		}
	}
	if len(cloudRouteGrant) != 0 {
		routes = append(routes, managedAccountRoute(store.identity.DeviceID))
	}
	if store.accountRouteProjector != nil {
		projected, err := store.accountRouteProjector()
		if err == nil {
			for _, route := range projected {
				if err := validateAccountRouteConfig(route, store.identity.DeviceID); err != nil {
					return nil, nil, nil, fmt.Errorf("account Route projector returned invalid route: %w", err)
				}
			}
			routes = append(routes, projected...)
		}
	}
	if len(routes) == 0 {
		return nil, nil, nil, nil
	}
	projection := &remoteauthpb.AccountRouteProjection{
		Identity: &remoteauthpb.EndpointDaemonIdentity{
			DeviceId: store.identity.DeviceID, DevicePublicKey: append([]byte(nil), store.identity.PublicKey...), DeviceFingerprint: store.identity.Fingerprint,
		},
		SuggestedLabel: clientLabel,
		Routes:         routes,
	}
	if err := validateAccountRouteProjection(projection, store.identity.DeviceID, store.identity.Fingerprint, store.identity.PublicKey); err != nil {
		return nil, nil, nil, err
	}
	return cloudRouteGrant, cloudEdgeLocator, projection, nil
}

func managedAccountRoute(deviceID string) *remoteauthpb.EndpointRouteConfigV1 {
	return &remoteauthpb.EndpointRouteConfigV1{
		SchemaVersion: accountRouteSchemaVersion, RouteId: "cloud", Enabled: true, Source: remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD,
		Route: &remoteauthpb.EndpointRouteConfigV1_ManagedWebrtc{ManagedWebrtc: &remoteauthpb.ManagedWebRTCRouteConfig{
			TargetDeviceId: deviceID, RelayMode: remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_AUTO,
			RelayTransport: remoteauthpb.ManagedWebRTCRelayTransport_MANAGED_WEBRTC_RELAY_TRANSPORT_AUTO,
		}},
	}
}

// RevokeEphemeralGrant removes one ephemeral grant immediately.
func (store *AccessStore) RevokeEphemeralGrant(grantID string) bool {
	if store == nil {
		return false
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	grantID = strings.TrimSpace(grantID)
	if _, ok := store.ephemeralGrants[grantID]; !ok {
		return false
	}
	delete(store.ephemeralGrants, grantID)
	store.rebuildClientGrantIndexLocked()
	store.notifyAccessChangedLocked()
	return true
}

// AllowsClientPublicKey 是 AgentGateway 处理 Cloud offer 前的 daemon-local AccessStore 预检查。
// 索引是持久 grants 的内存派生值；不存在、过期或全部撤销均 fail closed。
func (store *AccessStore) AllowsClientPublicKey(publicKey ed25519.PublicKey, now time.Time) bool {
	if store == nil || len(publicKey) != ed25519.PublicKeySize {
		return false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	fingerprint := Fingerprint(publicKey)
	store.mu.RLock()
	defer store.mu.RUnlock()
	if store.closed {
		return false
	}
	for grantID := range store.clientGrants[fingerprint] {
		record, ok := store.grants[grantID]
		if !ok {
			record, ok = store.ephemeralGrants[grantID]
		}
		if ok && record.RevokedAt.IsZero() && record.Claims.NotBefore.Before(now.Add(ClockSkewTolerance)) && grantUnexpiredAt(record.Claims.ExpiresAt, now.Add(-ClockSkewTolerance)) {
			return true
		}
	}
	return false
}

// ListClientAccess 返回按 GrantID 排序的脱敏 client-bound grant 投影。
// 该只读操作不刷新时间戳、不清理过期记录且不写磁盘，便于 daemon 在 Cloud/数据库不可用时继续离线管理。
func (store *AccessStore) ListClientAccess() []ClientAccessRecord {
	if store == nil {
		return nil
	}
	store.mu.RLock()
	if store.closed {
		store.mu.RUnlock()
		return nil
	}
	records := make([]ClientAccessRecord, 0, len(store.grants)+len(store.ephemeralGrants))
	for _, grant := range store.grants {
		records = append(records, clientAccessRecordFromStored(grant))
	}
	for _, grant := range store.ephemeralGrants {
		records = append(records, clientAccessRecordFromStored(grant))
	}
	store.mu.RUnlock()
	sort.Slice(records, func(i, j int) bool { return records[i].GrantID < records[j].GrantID })
	return records
}

// GrantActive 是 core transport admission 与 Direct preauth 共用的窄只读查询。
// 请求必须携带已验证 claims 的规范 GrantID 和可选绝对期限；零期限表示永久。
// 未知、撤销、过期或期限不匹配都 fail closed。
func (store *AccessStore) GrantActive(grantID string, expiresAt, now time.Time) bool {
	if store == nil {
		return false
	}
	grantID = strings.TrimSpace(grantID)
	if grantID == "" {
		return false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	store.mu.RLock()
	record, ok := store.grants[grantID]
	if !ok {
		record, ok = store.ephemeralGrants[grantID]
	}
	active := !store.closed && ok && record.RevokedAt.IsZero() &&
		record.Claims.GrantID == grantID && record.Claims.ExpiresAt.Equal(expiresAt.UTC()) && grantUnexpiredAt(record.Claims.ExpiresAt, now.UTC())
	store.mu.RUnlock()
	return active
}

// RevokeGrant 原子撤销指定 client-bound grant，重启后仍由同一 AccessStore 拒绝普通 capability handshake。
// 重复撤销保持幂等且不重写 state；未知 GrantID 返回错误，调用方不能用删除客户端本地 ref 冒充 daemon 撤销。
func (store *AccessStore) RevokeGrant(grantID string) (ClientAccessRecord, error) {
	if store == nil {
		return ClientAccessRecord{}, fmt.Errorf("client access store is nil")
	}
	grantID = strings.TrimSpace(grantID)
	if grantID == "" {
		return ClientAccessRecord{}, fmt.Errorf("client access revoke requires grant_id")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return ClientAccessRecord{}, err
	}
	record, ok := store.grants[grantID]
	if !ok {
		return ClientAccessRecord{}, fmt.Errorf("client access grant not found")
	}
	if !record.RevokedAt.IsZero() {
		return clientAccessRecordFromStored(record), nil
	}
	oldTickets, oldGrants := cloneTicketRecords(store.tickets), cloneGrantRecords(store.grants)
	oldRevision := store.accessProjectionRevision
	now := store.now().UTC()
	store.compactLocked(now)
	record.RevokedAt = now
	store.grants[grantID] = record
	store.accessProjectionRevision++
	if err := store.persistLocked(); err != nil {
		if !privateFileWritePublished(err) {
			store.tickets, store.grants, store.accessProjectionRevision = oldTickets, oldGrants, oldRevision
		}
		return ClientAccessRecord{}, err
	}
	store.notifyAccessChangedLocked()
	return clientAccessRecordFromStored(record), nil
}

// RevokeSubjectKeyByOrigin atomically revokes every persistent, not-yet-revoked
// grant for one client subject key that was issued by origin. Ephemeral grants
// and grants from any other origin or subject are left untouched. Matching is
// only against the durable grant table: a QR/assist/manual pairing grant for the
// same client key must survive an account-subject revocation.
func (store *AccessStore) RevokeSubjectKeyByOrigin(subjectKeyFingerprint string, origin GrantOrigin) ([]string, error) {
	if store == nil {
		return nil, fmt.Errorf("client access store is nil")
	}
	subjectKeyFingerprint = strings.TrimSpace(subjectKeyFingerprint)
	if subjectKeyFingerprint == "" {
		return nil, fmt.Errorf("client access subject revoke requires subject_key_fingerprint")
	}
	return store.revokeByOrigin(subjectKeyFingerprint, origin)
}

// RevokeAllByOrigin atomically revokes every persistent, not-yet-revoked grant
// issued by origin. It is used when an account daemon is DELETED and must remove
// only origin=account_attested grants while preserving local/QR/assist/SSH
// access. It never deletes grant records and is idempotent.
func (store *AccessStore) RevokeAllByOrigin(origin GrantOrigin) ([]string, error) {
	return store.revokeByOrigin("", origin)
}

func (store *AccessStore) revokeByOrigin(subjectKeyFingerprint string, origin GrantOrigin) ([]string, error) {
	if store == nil {
		return nil, fmt.Errorf("client access store is nil")
	}
	origin = GrantOrigin(strings.ToLower(strings.TrimSpace(string(origin))))
	switch origin {
	case GrantOriginQRClaim, GrantOriginAssistCode, GrantOriginAccountAttested:
	default:
		return nil, fmt.Errorf("%w: unsupported grant origin %q", ErrGrantPolicyInvalid, origin)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureOpenLocked(); err != nil {
		return nil, err
	}
	grantIDs := make([]string, 0)
	for grantID, record := range store.grants {
		if !record.RevokedAt.IsZero() {
			continue
		}
		if GrantOrigin(strings.ToLower(strings.TrimSpace(string(record.Claims.Policy.Origin)))) != origin {
			continue
		}
		if subjectKeyFingerprint != "" && strings.TrimSpace(record.Claims.SubjectKeyFingerprint) != subjectKeyFingerprint {
			continue
		}
		grantIDs = append(grantIDs, grantID)
	}
	sort.Strings(grantIDs)
	if len(grantIDs) == 0 {
		return []string{}, nil
	}
	oldGrants := cloneGrantRecords(store.grants)
	oldRevision := store.accessProjectionRevision
	now := store.now().UTC()
	for _, grantID := range grantIDs {
		record := store.grants[grantID]
		record.RevokedAt = now
		store.grants[grantID] = record
	}
	store.accessProjectionRevision++
	if err := store.persistLocked(); err != nil {
		if !privateFileWritePublished(err) {
			store.grants = oldGrants
			store.accessProjectionRevision = oldRevision
			store.rebuildClientGrantIndexLocked()
		}
		return nil, err
	}
	store.notifyAccessChangedLocked()
	return grantIDs, nil
}

// Revoked 实现普通 capability handshake 的 daemon-local 只读撤销查询。
// 未登记 ID 或已关闭 store 一律 fail closed；已知有效记录只读内存，不访问 Cloud、文件或数据库，也不产生写入。
func (store *AccessStore) Revoked(revocationID string) bool {
	if store == nil {
		return true
	}
	store.mu.RLock()
	record, ok := store.grants[strings.TrimSpace(revocationID)]
	if !ok {
		record, ok = store.ephemeralGrants[strings.TrimSpace(revocationID)]
	}
	closed := store.closed
	store.mu.RUnlock()
	return closed || !ok || !record.RevokedAt.IsZero()
}

// Revoked 返回只读 snapshot 中的撤销结论；未知 ID 仍 fail closed。
func (snapshot *AccessSnapshot) Revoked(revocationID string) bool {
	if snapshot == nil {
		return true
	}
	record, ok := snapshot.grants[strings.TrimSpace(revocationID)]
	return !ok || !record.RevokedAt.IsZero()
}

func (store *AccessStore) ensureOpenLocked() error {
	if store.closed || store.owner == nil {
		return fmt.Errorf("client access store is closed")
	}
	return nil
}

func (store *AccessStore) persistLocked() error {
	state := storedAccessState{
		Version: accessStoreVersion, IssuerDeviceID: store.identity.DeviceID, IssuerFingerprint: store.identity.Fingerprint,
		Tickets: store.tickets, Grants: store.grants, AccessProjectionRevision: store.accessProjectionRevision,
	}
	signingBytes, err := accessStateSigningBytes(state)
	if err != nil {
		return err
	}
	state.StateSignature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(store.identity.PrivateKey, signingBytes))
	payload, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode client access store: %w", err)
	}
	if err := store.writeFile(store.path, append(payload, '\n')); err != nil {
		return fmt.Errorf("persist client access store: %w", err)
	}
	return nil
}

func (store *AccessStore) notifyAccessChangedLocked() {
	select {
	case store.changes <- struct{}{}:
	default:
	}
}

func loadStoredAccessState(path string, identity Identity) (storedAccessState, bool, error) {
	payload, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return storedAccessState{}, false, nil
	}
	if err != nil {
		return storedAccessState{}, false, fmt.Errorf("read client access store: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var state storedAccessState
	if err := decoder.Decode(&state); err != nil {
		if legacy, found, legacyErr := loadLegacyStoredAccessState(payload, identity); legacyErr == nil && found {
			return legacy, true, nil
		}
		return storedAccessState{}, false, fmt.Errorf("decode client access store: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return storedAccessState{}, false, fmt.Errorf("decode client access store: trailing data")
	}
	if state.Version != accessStoreVersion || state.IssuerDeviceID != identity.DeviceID || state.IssuerFingerprint != identity.Fingerprint {
		return storedAccessState{}, false, fmt.Errorf("client access store version or issuer identity is invalid")
	}
	signature, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(state.StateSignature))
	if err != nil || len(signature) != ed25519.SignatureSize {
		return storedAccessState{}, false, fmt.Errorf("client access store signature is invalid")
	}
	signingBytes, err := accessStateSigningBytes(state)
	if err != nil || !ed25519.Verify(identity.PublicKey, signingBytes, signature) {
		return storedAccessState{}, false, fmt.Errorf("client access store signature does not match daemon identity")
	}
	if state.Tickets == nil {
		state.Tickets = map[string]storedPairingTicket{}
	}
	if state.Grants == nil {
		state.Grants = map[string]storedAccessGrant{}
	}
	return state, true, nil
}

func accessStateSigningBytes(state storedAccessState) ([]byte, error) {
	return accessStateSigningBytesWithDomain(state, accessStateSignatureDomain)
}

func accessStateSigningBytesWithDomain(state storedAccessState, domain string) ([]byte, error) {
	state.StateSignature = ""
	payload, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("encode client access state signature input: %w", err)
	}
	return append([]byte(domain+"\x00"), payload...), nil
}

func (store *AccessStore) validateLoadedState() error {
	if store.accessProjectionRevision == 0 && len(store.grants) != 0 {
		return fmt.Errorf("client access store projection revision is invalid")
	}
	for ticketID, record := range store.tickets {
		claims := normalizePairingTicketClaims(record.Claims)
		if ticketID != claims.TicketID || claims.IssuerDeviceID != store.identity.DeviceID || claims.IssuerDeviceFingerprint != store.identity.Fingerprint ||
			validatePairingTicketClaims(claims) != nil || !validPayloadDigest(record.TicketDigest) {
			return fmt.Errorf("client access store ticket %q is invalid", ticketID)
		}
		if record.GrantID == "" {
			if record.SubjectKeyFingerprint != "" || record.ClientLabel != "" || record.ResultGrantDigest != "" ||
				record.DeliveryReceiptDigest != "" || record.CloudRouteGrantDigest != "" || record.CloudEdgeLocatorDigest != "" || !record.RedeemedAt.IsZero() || !record.DeliveryGraceUntil.IsZero() {
				return fmt.Errorf("client access store ticket %q has partial redemption", ticketID)
			}
			continue
		}
		if record.Ephemeral {
			// Ephemeral grants are intentionally memory-only; any persisted ticket
			// is dropped by compactLocked during the next mutation.
			continue
		}
		grant, ok := store.grants[record.GrantID]
		if !ok || grant.Claims.GrantID != record.GrantID || grant.Claims.SubjectKeyFingerprint != record.SubjectKeyFingerprint ||
			grant.ClientLabel != record.ClientLabel || grant.AccessLabel != record.AccessLabel || !record.RedeemedAt.Equal(grant.Claims.IssuedAt) ||
			!record.DeliveryGraceUntil.After(record.RedeemedAt) || !validPayloadDigest(record.ResultGrantDigest) || !validPayloadDigest(record.DeliveryReceiptDigest) {
			return fmt.Errorf("client access store ticket %q grant link is invalid", ticketID)
		}
		hasManagedRouteMaterial := len(grant.CloudRouteGrant) != 0 || len(grant.CloudEdgeLocator) != 0 || record.CloudRouteGrantDigest != "" || record.CloudEdgeLocatorDigest != ""
		if hasManagedRouteMaterial && (len(grant.CloudRouteGrant) == 0 || len(grant.CloudEdgeLocator) == 0 || !validPayloadDigest(record.CloudRouteGrantDigest) || !validPayloadDigest(record.CloudEdgeLocatorDigest)) {
			return fmt.Errorf("client access store ticket %q managed route material is incomplete", ticketID)
		}
		result, err := store.pairingResultFromStored(record)
		if err != nil || result.Policy != claims.Policy {
			return fmt.Errorf("client access store ticket %q result is invalid", ticketID)
		}
	}
	for grantID, record := range store.grants {
		claims := normalizeClaims(record.Claims)
		if grantID != claims.GrantID || claims.RevocationID != grantID || claims.IssuerDeviceID != store.identity.DeviceID ||
			claims.IssuerDeviceFingerprint != store.identity.Fingerprint || validateClaims(claims) != nil {
			return fmt.Errorf("client access store grant %q is invalid", grantID)
		}
		grant, err := Issue(store.identity.PrivateKey, claims)
		if err != nil {
			return fmt.Errorf("client access store grant %q cannot be reconstructed", grantID)
		}
		parsed, err := verifyGrantEnvelope(grant, store.identity.Fingerprint)
		if err != nil || parsed != claims {
			return fmt.Errorf("client access store grant %q reconstruction is invalid", grantID)
		}
		if (len(record.CloudRouteGrant) == 0) != (len(record.CloudEdgeLocator) == 0) {
			return fmt.Errorf("client access store grant %q route material is partial", grantID)
		}
		projection, err := decodeAccountRouteProjection(record.AccountRoute)
		if err != nil {
			return fmt.Errorf("client access store grant %q account route is invalid", grantID)
		}
		if projection != nil {
			if err := validateAccountRouteProjection(projection, store.identity.DeviceID, store.identity.Fingerprint, store.identity.PublicKey); err != nil {
				return fmt.Errorf("client access store grant %q account route is invalid: %w", grantID, err)
			}
			if accountRouteProjectionHasManagedRoute(projection) && (len(record.CloudRouteGrant) == 0 || len(record.CloudEdgeLocator) == 0) {
				return fmt.Errorf("client access store grant %q account route lacks Cloud material", grantID)
			}
		}
	}
	return nil
}

func (store *AccessStore) pairingResultFromStored(ticket storedPairingTicket) (PairingExchangeResult, error) {
	grant, ok := store.grants[ticket.GrantID]
	if !ok {
		grant, ok = store.ephemeralGrants[ticket.GrantID]
	}
	if !ok {
		return PairingExchangeResult{}, fmt.Errorf("stored pairing grant is missing")
	}
	boundGrant, err := Issue(store.identity.PrivateKey, grant.Claims)
	if err != nil {
		return PairingExchangeResult{}, fmt.Errorf("stored pairing grant cannot be reconstructed")
	}
	if subtle.ConstantTimeCompare([]byte(payloadDigest([]byte(boundGrant))), []byte(ticket.ResultGrantDigest)) != 1 {
		return PairingExchangeResult{}, fmt.Errorf("stored pairing grant digest mismatch")
	}
	receipt := pairingDeliveryReceipt(store.identity.PrivateKey, ticket.Claims.TicketID, ticket.SubjectKeyFingerprint, ticket.GrantID)
	if subtle.ConstantTimeCompare([]byte(payloadDigest([]byte(receipt))), []byte(ticket.DeliveryReceiptDigest)) != 1 {
		return PairingExchangeResult{}, fmt.Errorf("stored pairing receipt digest mismatch")
	}
	if ticket.CloudRouteGrantDigest != "" && subtle.ConstantTimeCompare([]byte(payloadDigest(grant.CloudRouteGrant)), []byte(ticket.CloudRouteGrantDigest)) != 1 {
		return PairingExchangeResult{}, fmt.Errorf("stored managed Route grant digest mismatch")
	}
	if ticket.CloudEdgeLocatorDigest != "" && subtle.ConstantTimeCompare([]byte(payloadDigest(grant.CloudEdgeLocator)), []byte(ticket.CloudEdgeLocatorDigest)) != 1 {
		return PairingExchangeResult{}, fmt.Errorf("stored managed Edge locator digest mismatch")
	}
	return PairingExchangeResult{
		TicketID: ticket.Claims.TicketID, Grant: boundGrant, GrantID: ticket.GrantID, DeliveryReceipt: receipt,
		SubjectKeyFingerprint: ticket.SubjectKeyFingerprint, Policy: grant.Claims.Policy, ExpiresAt: grant.Claims.ExpiresAt.UTC(), CloudRouteGrant: append([]byte(nil), grant.CloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), grant.CloudEdgeLocator...),
	}, nil
}

func (store *AccessStore) rebuildClientGrantIndexLocked() {
	store.clientGrants = make(map[string]map[string]struct{})
	for grantID, record := range store.grants {
		store.indexGrantLocked(record.Claims.SubjectKeyFingerprint, grantID)
	}
	for grantID, record := range store.ephemeralGrants {
		store.indexGrantLocked(record.Claims.SubjectKeyFingerprint, grantID)
	}
}

func (store *AccessStore) indexGrantLocked(fingerprint, grantID string) {
	if store.clientGrants[fingerprint] == nil {
		store.clientGrants[fingerprint] = make(map[string]struct{})
	}
	store.clientGrants[fingerprint][grantID] = struct{}{}
}

func (store *AccessStore) compactLocked(now time.Time) bool {
	changed := false
	for ticketID, record := range store.tickets {
		if record.Ephemeral {
			if !now.Before(record.DeliveryGraceUntil) {
				delete(store.tickets, ticketID)
			}
			continue
		}
		if record.GrantID == "" {
			if !now.Before(record.Claims.ExpiresAt.Add(expiredTicketRetention)) {
				delete(store.tickets, ticketID)
			}
			continue
		}
		if !record.DeliveryGraceUntil.IsZero() && !now.Before(record.DeliveryGraceUntil) {
			delete(store.tickets, ticketID)
		}
	}
	for grantID, record := range store.grants {
		if !record.Claims.ExpiresAt.IsZero() && !now.Before(record.Claims.ExpiresAt.Add(expiredGrantRecordRetention)) {
			delete(store.grants, grantID)
			changed = true
		}
	}
	if changed {
		store.rebuildClientGrantIndexLocked()
	}
	return changed
}

func pairingBundleHasManagedRoute(bundle *PairingBundle) bool {
	if bundle == nil {
		return false
	}
	for _, route := range bundle.GetRoutes() {
		if route.GetManagedWebrtc() != nil {
			return true
		}
	}
	return false
}

func pairingDeliveryReceipt(privateKey ed25519.PrivateKey, ticketID, subjectFingerprint, grantID string) string {
	return pairingDeliveryReceiptWithFormat(privateKey, pairingReceiptDomain, "anytty-pairing-receipt-v1", ticketID, subjectFingerprint, grantID)
}

func pairingDeliveryReceiptWithFormat(privateKey ed25519.PrivateKey, domain, prefix, ticketID, subjectFingerprint, grantID string) string {
	digest := sha256.Sum256([]byte(domain + "\x00" + ticketID + "\x00" + subjectFingerprint + "\x00" + grantID))
	signature := ed25519.Sign(privateKey, digest[:])
	return prefix + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func payloadDigest(payload []byte) string {
	digest := sha256.Sum256(payload)
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func validPayloadDigest(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(value))
	return err == nil && len(decoded) == sha256.Size
}

func cloneTicketRecords(source map[string]storedPairingTicket) map[string]storedPairingTicket {
	cloned := make(map[string]storedPairingTicket, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func cloneGrantRecords(source map[string]storedAccessGrant) map[string]storedAccessGrant {
	cloned := make(map[string]storedAccessGrant, len(source))
	for key, value := range source {
		value.CloudRouteGrant = append([]byte(nil), value.CloudRouteGrant...)
		value.CloudEdgeLocator = append([]byte(nil), value.CloudEdgeLocator...)
		value.AccountRoute = append([]byte(nil), value.AccountRoute...)
		cloned[key] = value
	}
	return cloned
}

func clientAccessRecordFromStored(record storedAccessGrant) ClientAccessRecord {
	return ClientAccessRecord{
		GrantID: record.Claims.GrantID, RevocationID: record.Claims.RevocationID, SubjectKeyFingerprint: record.Claims.SubjectKeyFingerprint,
		AccessLabel: record.AccessLabel, ClientLabel: record.ClientLabel, Policy: record.Claims.Policy, IssuedAt: record.Claims.IssuedAt.UTC(),
		ExpiresAt: record.Claims.ExpiresAt.UTC(), RevokedAt: record.RevokedAt.UTC(),
	}
}
