// Package remoteauth 定义 managed DataChannel 使用的公开端到端设备身份、能力授权与配对状态机。
package remoteauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	grantPrefix   = "anytty-grant-v3"
	grantPrefixV2 = "anytty-grant-v2"
)

var (
	// ErrGrantMalformed 表示 capability envelope、claims 或必填字段不符合当前版本。
	ErrGrantMalformed = errors.New("remote capability grant malformed")
	// ErrGrantFingerprintMismatch 表示 grant 签发 key 与本地 pin 或 claims 中 issuer fingerprint 不一致。
	ErrGrantFingerprintMismatch = errors.New("remote capability grant fingerprint mismatch")
	// ErrGrantSignatureInvalid 表示 Ed25519 capability 签名无效。
	ErrGrantSignatureInvalid = errors.New("remote capability grant signature invalid")
	// ErrGrantNotActive 表示当前时间早于 capability not_before。
	ErrGrantNotActive = errors.New("remote capability grant not active")
	// ErrGrantExpired 表示 capability 已达到或超过 expires_at。
	ErrGrantExpired = errors.New("remote capability grant expired")
	// ErrGrantRevoked 表示 daemon-local revocation truth 已撤销该 capability。
	ErrGrantRevoked = errors.New("remote capability grant revoked")
	// ErrGrantPolicyInvalid 表示授权级别、模式、来源或管理员位非法。
	ErrGrantPolicyInvalid = errors.New("remote capability grant policy invalid")
	// ErrGrantSubjectMismatch 表示 grant 绑定的 ClientAccessIdentity 与当前证明私钥持有权的客户端公钥不一致。
	ErrGrantSubjectMismatch = errors.New("remote capability grant subject key mismatch")
	// ErrAssistCodeInvalid 表示协助码格式、有效期或状态无效。
	ErrAssistCodeInvalid = errors.New("assist code invalid")
	// ErrAssistHostDenied 表示被控端拒绝协助请求。
	ErrAssistHostDenied = errors.New("assist host denied")
	// ErrAssistConsentTimeout 表示被控端未在有效期内确认。
	ErrAssistConsentTimeout = errors.New("assist consent timeout")
)

// AccessLevel 是唯一有安全边界差异的两档权限。
// full 表示终端、桌面、文件、浏览器统一放行；view_only 只允许桌面只读观看。
type AccessLevel string

const (
	AccessLevelFull     AccessLevel = "full"
	AccessLevelViewOnly AccessLevel = "view_only"
)

// GrantMode 描述授权的生命周期。
type GrantMode string

const (
	GrantModePersistent GrantMode = "persistent"
	GrantModeEphemeral  GrantMode = "ephemeral"
)

// GrantOrigin 用于审计与 UI 展示，不改变运行时校验规则。
type GrantOrigin string

const (
	GrantOriginQRClaim         GrantOrigin = "qr_claim"
	GrantOriginAssistCode      GrantOrigin = "assist_code"
	GrantOriginAccountAttested GrantOrigin = "account_attested"
)

// AccessPolicy 是 2×2 极简授权模型，替代旧的逐项文件/终端/事件 scope。
type AccessPolicy struct {
	Level        AccessLevel `json:"level"`
	Mode         GrantMode   `json:"mode"`
	Origin       GrantOrigin `json:"origin"`
	ManageAccess bool        `json:"manage_access,omitempty"`
}

// DefaultPersistentPolicy 返回离线 QR/MXP2 配对默认的完整持久权限。
func DefaultPersistentPolicy() AccessPolicy {
	return AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginQRClaim}
}

// DefaultViewOnlyPolicy 返回只读持久配对策略。
func DefaultViewOnlyPolicy() AccessPolicy {
	return AccessPolicy{Level: AccessLevelViewOnly, Mode: GrantModePersistent, Origin: GrantOriginQRClaim}
}

// DefaultEphemeralPolicy 返回一次性远程协助策略。
func DefaultEphemeralPolicy(origin GrantOrigin, level AccessLevel) AccessPolicy {
	return AccessPolicy{Level: level, Mode: GrantModeEphemeral, Origin: origin}
}

// Validate 检查 level/mode/origin 以及 ephemeral 模式的管理员位约束。
func (policy AccessPolicy) Validate() error {
	switch policy.Level {
	case AccessLevelFull, AccessLevelViewOnly:
	default:
		return fmt.Errorf("%w: level is required", ErrGrantPolicyInvalid)
	}
	switch policy.Mode {
	case GrantModePersistent, GrantModeEphemeral:
	default:
		return fmt.Errorf("%w: mode is required", ErrGrantPolicyInvalid)
	}
	switch policy.Origin {
	case GrantOriginQRClaim, GrantOriginAssistCode, GrantOriginAccountAttested:
	default:
		return fmt.Errorf("%w: origin is required", ErrGrantPolicyInvalid)
	}
	if policy.Mode == GrantModeEphemeral && policy.ManageAccess {
		return fmt.Errorf("%w: ephemeral grants cannot manage access", ErrGrantPolicyInvalid)
	}
	return nil
}

// AllowsFullAccess 报告该策略是否允许终端、文件、浏览器与桌面输入。
func (policy AccessPolicy) AllowsFullAccess() bool {
	return policy.Level == AccessLevelFull
}

// Contains 报告 candidate 的权限是否完全落在 current 内。
// 授权模式与来源不参与权限扩张判断；view_only 永远是更小的权限。
func (policy AccessPolicy) Contains(candidate AccessPolicy) bool {
	if policy.Level != AccessLevelFull && candidate.Level == AccessLevelFull {
		return false
	}
	if candidate.ManageAccess && !policy.ManageAccess {
		return false
	}
	return true
}

// Claims 是 remote daemon 签发并验证的 client-bound capability grant 内容。
// SubjectKeyFingerprint 绑定一个 Endpoint 专用 ClientAccessIdentity；issuer、subject、有效期、独立 revocation ID、nonce 和 policy
// 都由 DeviceIdentity 签名，Hub/Companion 不读取或修改这些授权字段。
type Claims struct {
	Version                 uint32       `json:"version"`
	GrantID                 string       `json:"grant_id"`
	IssuerDeviceID          string       `json:"issuer_device_id"`
	IssuerDeviceFingerprint string       `json:"issuer_device_fingerprint"`
	SubjectKeyFingerprint   string       `json:"subject_key_fingerprint"`
	Policy                  AccessPolicy `json:"policy"`
	IssuedAt                time.Time    `json:"issued_at"`
	NotBefore               time.Time    `json:"not_before"`
	ExpiresAt               time.Time    `json:"expires_at"`
	RevocationID            string       `json:"revocation_id"`
	Nonce                   string       `json:"nonce"`
}

// AssistAuthorizeRequest is the daemon-local input for one assistance-code request.
type AssistAuthorizeRequest struct {
	AssistCode            string
	ClientLabel           string
	ClientPublicKey       ed25519.PublicKey
	SubjectKeyFingerprint string
	RequestedLevel        AccessLevel
}

// AssistAuthorizer validates an assistance code and waits for host consent.
type AssistAuthorizer interface {
	Authorize(ctx context.Context, req AssistAuthorizeRequest, onPending func(requestID string, deadline time.Time) error) (AccessLevel, error)
}

type legacyScope struct {
	AllowDaemon        bool   `json:"allow_daemon,omitempty"`
	TerminalID         string `json:"terminal_id,omitempty"`
	MachineEventsOnly  bool   `json:"machine_events_only,omitempty"`
	FileReadMetadata   bool   `json:"file_read_metadata,omitempty"`
	FileReadContent    bool   `json:"file_read_content,omitempty"`
	FileWriteContent   bool   `json:"file_write_content,omitempty"`
	FileMutate         bool   `json:"file_mutate,omitempty"`
	ManageClientAccess bool   `json:"manage_client_access,omitempty"`
}

type legacyClaims struct {
	Version                 uint32      `json:"version"`
	GrantID                 string      `json:"grant_id"`
	IssuerDeviceID          string      `json:"issuer_device_id"`
	IssuerDeviceFingerprint string      `json:"issuer_device_fingerprint"`
	SubjectKeyFingerprint   string      `json:"subject_key_fingerprint"`
	Scope                   legacyScope `json:"scope"`
	IssuedAt                time.Time   `json:"issued_at"`
	NotBefore               time.Time   `json:"not_before"`
	ExpiresAt               time.Time   `json:"expires_at"`
	RevocationID            string      `json:"revocation_id"`
	Nonce                   string      `json:"nonce"`
}

func legacyClaimsToClaims(legacy legacyClaims) Claims {
	level := AccessLevelViewOnly
	if legacy.Scope.AllowDaemon || legacy.Scope.FileReadMetadata || legacy.Scope.FileReadContent || legacy.Scope.FileWriteContent || legacy.Scope.FileMutate {
		level = AccessLevelFull
	}
	return Claims{
		Version: 3, GrantID: legacy.GrantID, IssuerDeviceID: legacy.IssuerDeviceID,
		IssuerDeviceFingerprint: legacy.IssuerDeviceFingerprint, SubjectKeyFingerprint: legacy.SubjectKeyFingerprint,
		Policy:   AccessPolicy{Level: level, Mode: GrantModePersistent, Origin: GrantOriginQRClaim, ManageAccess: legacy.Scope.ManageClientAccess},
		IssuedAt: legacy.IssuedAt, NotBefore: legacy.NotBefore, ExpiresAt: legacy.ExpiresAt,
		RevocationID: legacy.RevocationID, Nonce: legacy.Nonce,
	}
}

// RevocationChecker 是 daemon-local capability revocation ID 查询边界。
// Hub/relay 不拥有撤销真值；连接建立和重连时由签发设备查询本地 store。
type RevocationChecker interface {
	Revoked(revocationID string) bool
}

// Fingerprint 从 Ed25519 公钥生成稳定安全身份。
// fingerprint 是连接配置的 trust anchor，不是 hub device ID、endpoint label 或 grant ref。
func Fingerprint(publicKey ed25519.PublicKey) string {
	sum := sha256.Sum256(publicKey)
	return "ed25519-sha256:" + base64.RawURLEncoding.EncodeToString(sum[:])
}

// Issue 使用 remote daemon 的设备私钥签发 CapabilityGrant v3。
// grant 自包含 daemon 签名公钥和目标 ClientAccessIdentity fingerprint，但不包含任何私钥、Hub token 或 Cloud 授权结果。
func Issue(privateKey ed25519.PrivateKey, claims Claims) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("%w: requires ed25519 private key", ErrGrantMalformed)
	}
	publicKey := privateKey.Public().(ed25519.PublicKey)
	claims = normalizeClaims(claims)
	if claims.Version == 0 {
		claims.Version = 3
	}
	if claims.NotBefore.IsZero() {
		claims.NotBefore = claims.IssuedAt
	}
	if claims.RevocationID == "" {
		claims.RevocationID = claims.GrantID
	}
	claims.IssuerDeviceFingerprint = Fingerprint(publicKey)
	if claims.Nonce == "" {
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return "", fmt.Errorf("generate remote capability nonce: %w", err)
		}
		claims.Nonce = base64.RawURLEncoding.EncodeToString(nonce)
	}
	if err := validateClaims(claims); err != nil {
		return "", err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encode remote capability grant: %w", err)
	}
	payloadPart := base64.RawURLEncoding.EncodeToString(payload)
	publicPart := base64.RawURLEncoding.EncodeToString(publicKey)
	signingInput := strings.Join([]string{grantPrefix, payloadPart, publicPart}, ".")
	signature := ed25519.Sign(privateKey, []byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// Verify 校验 capability grant 的格式、签名、设备 fingerprint、有效期和撤销状态。
// expectedFingerprint 必须来自 connection registry 的安全身份；旧 session token、label 或 hub device ID 均不能替代。
func Verify(grant string, expectedFingerprint string, now time.Time, revocations RevocationChecker) (Claims, error) {
	claims, err := verifyGrantEnvelope(grant, expectedFingerprint)
	if err != nil {
		return Claims{}, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	if claims.NotBefore.After(now.Add(ClockSkewTolerance)) {
		return Claims{}, ErrGrantNotActive
	}
	if !grantUnexpiredAt(claims.ExpiresAt, now.Add(-ClockSkewTolerance)) {
		return Claims{}, ErrGrantExpired
	}
	if revocations != nil && revocations.Revoked(claims.RevocationID) {
		return Claims{}, ErrGrantRevoked
	}
	return claims, nil
}

func verifyGrantEnvelope(grant string, expectedFingerprint string) (Claims, error) {
	parts := strings.Split(strings.TrimSpace(grant), ".")
	if len(parts) != 4 || (parts[0] != grantPrefix && parts[0] != grantPrefixV2) {
		return Claims{}, fmt.Errorf("%w: unsupported envelope", ErrGrantMalformed)
	}
	publicKeyBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(publicKeyBytes) != ed25519.PublicKeySize {
		return Claims{}, fmt.Errorf("%w: invalid public key", ErrGrantMalformed)
	}
	publicKey := ed25519.PublicKey(publicKeyBytes)
	fingerprint := Fingerprint(publicKey)
	if subtle.ConstantTimeCompare([]byte(fingerprint), []byte(strings.TrimSpace(expectedFingerprint))) != 1 {
		return Claims{}, ErrGrantFingerprintMismatch
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || !ed25519.Verify(publicKey, []byte(strings.Join(parts[:3], ".")), signature) {
		return Claims{}, ErrGrantSignatureInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, fmt.Errorf("%w: decode payload: %v", ErrGrantMalformed, err)
	}
	var claims Claims
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&claims); err != nil {
		if parts[0] == grantPrefixV2 {
			var legacy legacyClaims
			legacyDecoder := json.NewDecoder(bytes.NewReader(payload))
			legacyDecoder.DisallowUnknownFields()
			if legacyErr := legacyDecoder.Decode(&legacy); legacyErr != nil {
				return Claims{}, fmt.Errorf("%w: decode legacy claims: %v", ErrGrantMalformed, err)
			}
			claims = legacyClaimsToClaims(legacy)
		} else {
			return Claims{}, fmt.Errorf("%w: decode claims: %v", ErrGrantMalformed, err)
		}
	} else if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Claims{}, fmt.Errorf("%w: trailing claims data", ErrGrantMalformed)
	}
	claims = normalizeClaims(claims)
	if subtle.ConstantTimeCompare([]byte(claims.IssuerDeviceFingerprint), []byte(fingerprint)) != 1 {
		return Claims{}, ErrGrantFingerprintMismatch
	}
	if err := validateClaims(claims); err != nil {
		return Claims{}, err
	}
	return claims, nil
}

func normalizeClaims(claims Claims) Claims {
	claims.GrantID = strings.TrimSpace(claims.GrantID)
	claims.IssuerDeviceID = strings.TrimSpace(claims.IssuerDeviceID)
	claims.IssuerDeviceFingerprint = strings.TrimSpace(claims.IssuerDeviceFingerprint)
	claims.SubjectKeyFingerprint = strings.TrimSpace(claims.SubjectKeyFingerprint)
	claims.Policy.Level = AccessLevel(strings.ToLower(strings.TrimSpace(string(claims.Policy.Level))))
	claims.Policy.Mode = GrantMode(strings.ToLower(strings.TrimSpace(string(claims.Policy.Mode))))
	claims.Policy.Origin = GrantOrigin(strings.ToLower(strings.TrimSpace(string(claims.Policy.Origin))))
	claims.IssuedAt = claims.IssuedAt.UTC()
	if !claims.NotBefore.IsZero() {
		claims.NotBefore = claims.NotBefore.UTC()
	}
	claims.ExpiresAt = claims.ExpiresAt.UTC()
	claims.RevocationID = strings.TrimSpace(claims.RevocationID)
	claims.Nonce = strings.TrimSpace(claims.Nonce)
	return claims
}

func validateClaims(claims Claims) error {
	if claims.Version != 3 {
		return fmt.Errorf("%w: unsupported version %d", ErrGrantMalformed, claims.Version)
	}
	if claims.GrantID == "" {
		return fmt.Errorf("%w: requires grant_id", ErrGrantMalformed)
	}
	if claims.IssuerDeviceID == "" {
		return fmt.Errorf("%w: requires issuer_device_id", ErrGrantMalformed)
	}
	if claims.IssuerDeviceFingerprint == "" {
		return fmt.Errorf("%w: requires issuer_device_fingerprint", ErrGrantMalformed)
	}
	if claims.SubjectKeyFingerprint == "" {
		return fmt.Errorf("%w: requires subject_key_fingerprint", ErrGrantMalformed)
	}
	if claims.RevocationID == "" || claims.Nonce == "" {
		return fmt.Errorf("%w: requires revocation_id and nonce", ErrGrantMalformed)
	}
	if err := claims.Policy.Validate(); err != nil {
		return err
	}
	if claims.IssuedAt.IsZero() || claims.NotBefore.IsZero() ||
		(!claims.ExpiresAt.IsZero() && (!claims.ExpiresAt.After(claims.NotBefore) || !claims.ExpiresAt.After(claims.IssuedAt))) {
		return fmt.Errorf("%w: requires valid issued_at, not_before and optional expires_at", ErrGrantMalformed)
	}
	return nil
}

func grantExpiryForLifetime(issuedAt time.Time, lifetime time.Duration) time.Time {
	if lifetime == 0 {
		return time.Time{}
	}
	return issuedAt.Add(lifetime).UTC()
}

func grantUnexpiredAt(expiresAt, now time.Time) bool {
	return expiresAt.IsZero() || expiresAt.After(now)
}
