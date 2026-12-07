package endpoint

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/timepolicy"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	// EndpointBootstrapBundleVersion 是 pool-signed bootstrap bundle 的唯一当前版本。
	EndpointBootstrapBundleVersion uint32 = 2
	// MaxPortableContractBytes 限制二维码、近端文件和 portable contract，防止不受信输入耗尽内存。
	MaxPortableContractBytes = 256 << 10
	// EndpointBootstrapSignatureProtocol 是 bootstrap 签名输入的跨语言 domain separator。
	EndpointBootstrapSignatureProtocol = "anytty.endpoint-bootstrap.signature"
	// PairingTicketSignatureProtocol 是 pairing ticket 签名输入的跨语言 domain separator。
	PairingTicketSignatureProtocol = "anytty.pairing-ticket.signature"
	// PortableSignatureVersion 是 bootstrap 与 pairing ticket canonical 签名输入的当前版本。
	PortableSignatureVersion uint32 = 1
)

// PairingTicketDescriptor 是 generated protobuf 中 pool-local 一次性授权票据的公开部分。
// ticket 只能打开受限 pairing handshake，不能直接访问 terminal/history/file。
type PairingTicketDescriptor = remoteauthpb.PairingTicketDescriptor

// EndpointBootstrapBundleV2 是 generated deterministic protobuf bootstrap contract。
// pool DeviceIdentity 对 canonical bytes 签名；Cloud、Hub、Relay 和 signaling 永远不得接收该消息中的授权材料。
type EndpointBootstrapBundleV2 = remoteauthpb.EndpointBootstrapBundleV2

// PairingTicketSigningBytes 返回 DeviceIdentity 签名一次性 ticket 的 canonical protobuf bytes。
// ticket.Signature 在输入中必须为空；issuer identity 会进入签名输入，防止 ticket 被移到另一 pool 的 bootstrap。
func PairingTicketSigningBytes(identity *remoteauthpb.EndpointDaemonIdentity, ticket *PairingTicketDescriptor) ([]byte, error) {
	if err := validateWireIdentity(identity, true); err != nil {
		return nil, fmt.Errorf("pairing ticket issuer identity: %w", err)
	}
	if err := validatePairingTicketFields(ticket, false, time.Time{}, false); err != nil {
		return nil, err
	}
	if len(ticket.GetSignature()) != 0 {
		return nil, connectionError(ErrorConfig, "pairing ticket signature must be empty while computing signing bytes")
	}
	return pairingTicketSigningBytesUnchecked(identity, ticket)
}

// EndpointBootstrapSigningBytes 返回 DeviceIdentity 签名完整 bootstrap 的 canonical protobuf bytes。
// bundle.BundleSignature 在输入中必须为空；内部 PairingTicket 必须已由同一 DeviceIdentity 签名。
func EndpointBootstrapSigningBytes(bundle *EndpointBootstrapBundleV2) ([]byte, error) {
	if err := validateEndpointBootstrapPayload(bundle, false, time.Time{}, false); err != nil {
		return nil, err
	}
	if len(bundle.GetBundleSignature()) != 0 {
		return nil, connectionError(ErrorConfig, "endpoint bootstrap signature must be empty while computing signing bytes")
	}
	return endpointBootstrapSigningBytesUnchecked(bundle)
}

// MarshalEndpointBootstrapBundle 校验并以 deterministic protobuf 编码 pool bootstrap。
// 签名方应先调用 EndpointBootstrapSigningBytes 获取 canonical bytes，签名后再调用本函数输出最终 bundle。
func MarshalEndpointBootstrapBundle(bundle *EndpointBootstrapBundleV2) ([]byte, error) {
	if err := validateEndpointBootstrapBundleAt(bundle, time.Time{}, false); err != nil {
		return nil, err
	}
	return marshalPortableContract(bundle)
}

// ParseEndpointBootstrapBundle 严格解析 pool bootstrap。
// unknown field、超限、身份 public key/fingerprint 不一致、local route 或客户端 policy/credential 字段全部 fail closed。
func ParseEndpointBootstrapBundle(payload []byte) (*EndpointBootstrapBundleV2, error) {
	return ParseEndpointBootstrapBundleAt(payload, time.Now())
}

// ParseEndpointBootstrapBundleAt 在调用方提供的时刻严格解析并验证 pool bootstrap。
// 该入口只供跨语言 deterministic harness 和显式时间边界测试；生产调用应使用 ParseEndpointBootstrapBundle。
func ParseEndpointBootstrapBundleAt(payload []byte, now time.Time) (*EndpointBootstrapBundleV2, error) {
	return parseEndpointBootstrapBundle(payload, now, true)
}

// ParseEndpointBootstrapBundleForExchange 严格验证 protobuf、identity 与两层签名，但不拒绝已经过期的 bundle。
// owning pool 的 AccessStore 只可用它恢复已原子消费且仍在 delivery grace 内的同 key 响应；首次兑换仍必须独立检查时效。
func ParseEndpointBootstrapBundleForExchange(payload []byte) (*EndpointBootstrapBundleV2, error) {
	return parseEndpointBootstrapBundle(payload, time.Time{}, false)
}

func parseEndpointBootstrapBundle(payload []byte, now time.Time, requireFreshness bool) (*EndpointBootstrapBundleV2, error) {
	bundle := &remoteauthpb.EndpointBootstrapBundleV2{}
	if err := unmarshalPortableContract(payload, bundle); err != nil {
		return nil, err
	}
	if err := validateEndpointBootstrapBundleAt(bundle, now, requireFreshness); err != nil {
		return nil, err
	}
	return bundle, nil
}

func marshalPortableContract(message proto.Message) ([]byte, error) {
	if message == nil || hasUnknownFields(message.ProtoReflect()) {
		return nil, connectionError(ErrorConfig, "portable endpoint contract contains unknown fields")
	}
	payload, err := (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		return nil, connectionError(ErrorConfig, "encode portable endpoint contract: %v", err)
	}
	if len(payload) > MaxPortableContractBytes {
		return nil, connectionError(ErrorSizeLimit, "portable endpoint contract exceeds %d bytes", MaxPortableContractBytes)
	}
	return payload, nil
}

func unmarshalPortableContract(payload []byte, message proto.Message) error {
	if len(payload) > MaxPortableContractBytes {
		return connectionError(ErrorSizeLimit, "portable endpoint contract exceeds %d bytes", MaxPortableContractBytes)
	}
	if len(payload) == 0 {
		return connectionError(ErrorConfig, "portable endpoint contract is empty")
	}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, message); err != nil {
		return connectionError(ErrorConfig, "decode portable endpoint contract: %v", err)
	}
	if hasUnknownFields(message.ProtoReflect()) {
		return connectionError(ErrorConfig, "portable endpoint contract contains unknown fields")
	}
	canonical, err := (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		return connectionError(ErrorConfig, "canonicalize portable endpoint contract: %v", err)
	}
	if !bytes.Equal(payload, canonical) {
		return connectionError(ErrorConfig, "portable endpoint contract is not canonical deterministic protobuf")
	}
	return nil
}

func validateEndpointBootstrapBundleAt(bundle *remoteauthpb.EndpointBootstrapBundleV2, now time.Time, requireFreshness bool) error {
	if err := validateEndpointBootstrapPayload(bundle, true, now, requireFreshness); err != nil {
		return err
	}
	signingBytes, err := endpointBootstrapSigningBytesUnchecked(bundle)
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(bundle.GetIdentity().GetDevicePublicKey()), signingBytes, bundle.GetBundleSignature()) {
		return connectionError(ErrorIdentityConflict, "endpoint bootstrap signature does not match pool identity")
	}
	return nil
}

func validateEndpointBootstrapPayload(bundle *remoteauthpb.EndpointBootstrapBundleV2, requireBundleSignature bool, now time.Time, requireFreshness bool) error {
	if bundle == nil || bundle.GetSchemaVersion() != EndpointBootstrapBundleVersion {
		return connectionError(ErrorUnsupportedVersion, "endpoint bootstrap version or bundle_id is invalid")
	}
	if err := validateIdentifier("endpoint bootstrap bundle", bundle.GetBundleId()); err != nil {
		return connectionError(ErrorConfig, "endpoint bootstrap bundle_id is invalid")
	}
	if err := validateWireIdentity(bundle.GetIdentity(), true); err != nil {
		return fmt.Errorf("endpoint bootstrap identity: %w", err)
	}
	if !validEndpointPlatform(bundle.GetPlatform()) {
		return connectionError(ErrorConfig, "endpoint bootstrap platform is invalid")
	}
	if bundle.GetIssuedAtUnixNano() <= 0 || bundle.GetExpiresAtUnixNano() <= bundle.GetIssuedAtUnixNano() {
		return connectionError(ErrorConfig, "endpoint bootstrap timestamps or signature are invalid")
	}
	if requireFreshness {
		if now.IsZero() {
			now = time.Now().UTC()
		} else {
			now = now.UTC()
		}
		if bundle.GetExpiresAtUnixNano() <= now.Add(-timepolicy.ClockSkewTolerance).UnixNano() || bundle.GetIssuedAtUnixNano() > now.Add(timepolicy.ClockSkewTolerance).UnixNano() {
			return connectionError(ErrorConfig, "endpoint bootstrap timestamps or signature are invalid")
		}
	}
	if requireBundleSignature && len(bundle.GetBundleSignature()) != ed25519.SignatureSize {
		return connectionError(ErrorConfig, "endpoint bootstrap signature is invalid")
	}
	if !requireBundleSignature && len(bundle.GetBundleSignature()) != 0 {
		return connectionError(ErrorConfig, "endpoint bootstrap signature must be empty while signing")
	}
	seenRoutes := make(map[string]struct{}, len(bundle.GetRoutes()))
	for _, route := range bundle.GetRoutes() {
		if err := validatePortableRoute(route, bundle.GetIdentity(), false); err != nil {
			return fmt.Errorf("endpoint bootstrap route: %w", err)
		}
		if _, duplicate := seenRoutes[route.GetRouteId()]; duplicate {
			return connectionError(ErrorRouteConflict, "endpoint bootstrap repeats route_id %q", route.GetRouteId())
		}
		seenRoutes[route.GetRouteId()] = struct{}{}
	}
	authorization := bundle.GetAuthorization()
	if authorization == nil || authorization.GetPayload() == nil {
		return connectionError(ErrorConfig, "endpoint bootstrap requires an authorization bootstrap")
	}
	if ticket := authorization.GetPairingTicket(); ticket != nil {
		if err := validatePairingTicketFields(ticket, true, now, requireFreshness); err != nil ||
			ticket.GetIssuedAtUnixNano() != bundle.GetIssuedAtUnixNano() || ticket.GetExpiresAtUnixNano() > bundle.GetExpiresAtUnixNano() {
			return connectionError(ErrorConfig, "pairing ticket is invalid")
		}
		signingBytes, err := pairingTicketSigningBytesUnchecked(bundle.GetIdentity(), ticket)
		if err != nil {
			return err
		}
		if !ed25519.Verify(ed25519.PublicKey(bundle.GetIdentity().GetDevicePublicKey()), signingBytes, ticket.GetSignature()) {
			return connectionError(ErrorIdentityConflict, "pairing ticket signature does not match pool identity")
		}
	} else if len(authorization.GetBoundGrant()) == 0 {
		return connectionError(ErrorConfig, "authorization bootstrap is empty")
	} else {
		// CONN002 验证 grant subject 与接收方 private-key possession 前，禁止把 opaque bytes 降级成 bearer grant。
		return connectionError(ErrorAuthorizationRequired, "bound capability grant verification is not available")
	}
	return nil
}

func validateWireIdentity(identity *remoteauthpb.EndpointDaemonIdentity, requirePublicKey bool) error {
	if identity == nil {
		return connectionError(ErrorConfig, "pool identity is required")
	}
	model := DaemonIdentity{DeviceID: identity.GetDeviceId(), DeviceFingerprint: identity.GetDeviceFingerprint()}
	if err := model.Validate(true); err != nil {
		return err
	}
	if len(identity.GetDevicePublicKey()) == 0 && !requirePublicKey {
		return nil
	}
	if len(identity.GetDevicePublicKey()) != ed25519.PublicKeySize || daemonPublicKeyFingerprint(ed25519.PublicKey(identity.GetDevicePublicKey())) != model.DeviceFingerprint {
		return connectionError(ErrorIdentityConflict, "pool public key does not match device_fingerprint")
	}
	return nil
}

func validatePortableRoute(route *remoteauthpb.EndpointRouteConfigV1, identity *remoteauthpb.EndpointDaemonIdentity, allowPolicy bool) error {
	if route == nil || validateIdentifier("portable route", route.GetRouteId()) != nil {
		return connectionError(ErrorConfig, "portable route_id is required")
	}
	if route.GetSchemaVersion() != RouteConfigVersion {
		return connectionError(ErrorUnsupportedVersion, "portable route version is unsupported")
	}
	if route.GetLocalUnix() != nil {
		return connectionError(ErrorConfig, "local-unix route is not portable")
	}
	if route.GetCredentialRef() != "" {
		return connectionError(ErrorConfig, "portable route cannot contain a source credential_ref")
	}
	if route.GetSource() != remoteauthpb.EndpointSource_ENDPOINT_SOURCE_UNSPECIFIED || route.GetPolicySource() != remoteauthpb.EndpointSource_ENDPOINT_SOURCE_UNSPECIFIED {
		return connectionError(ErrorConfig, "portable route cannot claim source provenance")
	}
	if !allowPolicy && (route.GetManualOnly() || route.Priority != nil) {
		return connectionError(ErrorConfig, "pool bootstrap cannot contain client route policy")
	}
	model, err := accessRouteFromWire(route, !allowPolicy || route.GetEnabled())
	if err != nil {
		return err
	}
	return model.Validate(DaemonIdentity{DeviceID: identity.GetDeviceId(), DeviceFingerprint: identity.GetDeviceFingerprint()})
}

func validatePairingTicketFields(ticket *remoteauthpb.PairingTicketDescriptor, requireSignature bool, now time.Time, requireFreshness bool) error {
	if ticket == nil || validateIdentifier("pairing ticket", ticket.GetTicketId()) != nil ||
		!validAccessPolicy(ticket.GetPolicy()) || ticket.GetIssuedAtUnixNano() <= 0 || ticket.GetExpiresAtUnixNano() <= ticket.GetIssuedAtUnixNano() ||
		len(ticket.GetNonce()) < 16 || ticket.GetMaxRedemptions() != 1 || ticket.GetGrantLifetimeSeconds() < 0 ||
		ticket.GetGrantLifetimeSeconds() > int64((365*24*time.Hour)/time.Second) {
		return connectionError(ErrorConfig, "pairing ticket is invalid")
	}
	if requireFreshness {
		if now.IsZero() {
			now = time.Now().UTC()
		} else {
			now = now.UTC()
		}
		if ticket.GetExpiresAtUnixNano() <= now.Add(-timepolicy.ClockSkewTolerance).UnixNano() || ticket.GetIssuedAtUnixNano() > now.Add(timepolicy.ClockSkewTolerance).UnixNano() {
			return connectionError(ErrorConfig, "pairing ticket is invalid")
		}
	}
	if requireSignature && len(ticket.GetSignature()) != ed25519.SignatureSize {
		return connectionError(ErrorConfig, "pairing ticket signature is invalid")
	}
	if !requireSignature && len(ticket.GetSignature()) != 0 {
		return connectionError(ErrorConfig, "pairing ticket signature must be empty while signing")
	}
	return nil
}

func validAccessPolicy(policy *remoteauthpb.AccessPolicy) bool {
	if policy == nil {
		return false
	}
	switch policy.GetLevel() {
	case remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL, remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY:
	default:
		return false
	}
	switch policy.GetMode() {
	case remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT, remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL:
	default:
		return false
	}
	switch policy.GetOrigin() {
	case remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM,
		remoteauthpb.GrantOrigin_GRANT_ORIGIN_ASSIST_CODE,
		remoteauthpb.GrantOrigin_GRANT_ORIGIN_ACCOUNT_ATTESTED:
	default:
		return false
	}
	return !(policy.GetMode() == remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL && policy.GetManageAccess())
}

// EndpointCandidateFromBootstrapBundle 把已验证的 pool bootstrap 投影为 assembler candidate。
// route hint 只增加可达方式，不携带客户端 priority、credential ref 或删除语义；授权材料仍由调用方写入 secure store。
func EndpointCandidateFromBootstrapBundle(bundle *EndpointBootstrapBundleV2) (EndpointCandidate, error) {
	if err := validateEndpointBootstrapBundleAt(bundle, time.Time{}, false); err != nil {
		return EndpointCandidate{}, err
	}
	candidate := EndpointCandidate{
		Source: SourceBootstrap,
		Identity: DaemonIdentity{
			DeviceID:          bundle.GetIdentity().GetDeviceId(),
			DeviceFingerprint: bundle.GetIdentity().GetDeviceFingerprint(),
		},
		SuggestedLabel: strings.TrimSpace(bundle.GetSuggestedLabel()),
		Platform:       bundle.GetPlatform(),
		Routes:         make([]AccessRoute, 0, len(bundle.GetRoutes())),
	}
	for _, wireRoute := range bundle.GetRoutes() {
		route, err := accessRouteFromWire(wireRoute, true)
		if err != nil {
			return EndpointCandidate{}, err
		}
		route.Source = SourceBootstrap
		route.PolicySource = SourceBootstrap
		candidate.Routes = append(candidate.Routes, route)
	}
	return candidate, nil
}

func daemonPublicKeyFingerprint(publicKey ed25519.PublicKey) string {
	digest := sha256.Sum256(publicKey)
	return "ed25519-sha256:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func pairingTicketSigningBytesUnchecked(identity *remoteauthpb.EndpointDaemonIdentity, ticket *remoteauthpb.PairingTicketDescriptor) ([]byte, error) {
	cloned := proto.Clone(ticket).(*remoteauthpb.PairingTicketDescriptor)
	cloned.Signature = nil
	return marshalPortableContract(&remoteauthpb.PairingTicketSignatureInput{
		Protocol: PairingTicketSignatureProtocol, Version: PortableSignatureVersion,
		IssuerDeviceId: identity.GetDeviceId(), IssuerDeviceFingerprint: identity.GetDeviceFingerprint(), Ticket: cloned,
	})
}

func endpointBootstrapSigningBytesUnchecked(bundle *remoteauthpb.EndpointBootstrapBundleV2) ([]byte, error) {
	cloned := proto.Clone(bundle).(*remoteauthpb.EndpointBootstrapBundleV2)
	cloned.BundleSignature = nil
	return marshalPortableContract(&remoteauthpb.EndpointBootstrapSignatureInput{
		Protocol: EndpointBootstrapSignatureProtocol, Version: PortableSignatureVersion, Bundle: cloned,
	})
}

func accessRouteFromWire(route *remoteauthpb.EndpointRouteConfigV1, enabled bool) (AccessRoute, error) {
	model := AccessRoute{
		ID: RouteID(strings.TrimSpace(route.GetRouteId())), DisplayName: route.GetDisplayName(), Enabled: enabled, ManualOnly: route.GetManualOnly(),
		CredentialRef: route.GetCredentialRef(), Source: mapWireSource(route.GetSource()), PolicySource: mapWireSource(route.GetPolicySource()),
	}
	if model.Source == "" {
		model.Source = SourceShare
	}
	if model.PolicySource == "" {
		model.PolicySource = model.Source
	}
	switch {
	case route.GetLocalUnix() != nil:
		model.Kind = RouteLocalUnix
		model.Socket = route.GetLocalUnix().GetSocket()
	case route.GetDirectWebrtcTcp() != nil:
		config := route.GetDirectWebrtcTcp()
		model.Kind = RouteDirectWebRTCTCP
		model.SignalingAddresses = append([]string(nil), config.GetSignalingAddresses()...)
		model.ICETCPAddresses = append([]string(nil), config.GetIceTcpAddresses()...)
		model.AdvertisedAddresses = append([]string(nil), config.GetAdvertisedAddresses()...)
		model.ServerName = config.GetServerName()
	case route.GetSshWebrtcTcp() != nil:
		config := route.GetSshWebrtcTcp()
		if config.GetPort() > 65535 {
			return AccessRoute{}, connectionError(ErrorConfig, "portable route port is invalid")
		}
		model.Kind = RouteSSHWebRTCTCP
		model.Host = config.GetHost()
		model.Port = uint16(config.GetPort())
		model.User = config.GetUser()
		model.ProxyJump = config.GetProxyJump()
		model.HostKeyFingerprints = append([]string(nil), config.GetHostKeyFingerprints()...)
		model.RemoteSignalingAddress = config.GetRemoteSignalingAddress()
		model.RemoteICETCPAddress = config.GetRemoteIceTcpAddress()
		model.SSHCredentialRef = config.GetSshCredentialRef()
		if descriptor := config.GetCredentialDescriptor(); descriptor != nil {
			model.CredentialDescriptor = &CredentialDescriptor{
				DescriptorID: descriptor.GetDescriptorId(), Kind: mapWireCredentialKind(descriptor.GetKind()), Exportable: descriptor.GetExportable(),
			}
		}
	case route.GetManagedWebrtc() != nil:
		config := route.GetManagedWebrtc()
		model.Kind = RouteManagedWebRTC
		model.TargetDeviceID = config.GetTargetDeviceId()
		model.AccountProfileRef = config.GetAccountProfileRef()
		model.RelayMode = mapWireRelayMode(config.GetRelayMode())
		model.RelayTransport = mapWireRelayTransport(config.GetRelayTransport())
	default:
		return AccessRoute{}, connectionError(ErrorConfig, "portable route has unknown kind")
	}
	if route.Priority != nil {
		priority := int(route.GetPriority())
		model.Priority = &priority
	}
	return model, nil
}

func hasUnknownFields(message protoreflect.Message) bool {
	if len(message.GetUnknown()) != 0 {
		return true
	}
	found := false
	message.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		switch {
		case field.IsList() && field.Message() != nil:
			list := value.List()
			for index := 0; index < list.Len(); index++ {
				if hasUnknownFields(list.Get(index).Message()) {
					found = true
					return false
				}
			}
		case field.IsMap() && field.MapValue().Message() != nil:
			value.Map().Range(func(_ protoreflect.MapKey, item protoreflect.Value) bool {
				if hasUnknownFields(item.Message()) {
					found = true
					return false
				}
				return true
			})
		case field.Message() != nil:
			found = hasUnknownFields(value.Message())
		}
		return !found
	})
	return found
}

func mapWireRelayMode(mode remoteauthpb.ManagedWebRTCRelayMode) RelayMode {
	switch mode {
	case remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_UNSPECIFIED,
		remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_AUTO:
		return RelayAuto
	case remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_DIRECT:
		return RelayDirect
	case remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_RELAY_ONLY:
		return RelayOnly
	case remoteauthpb.ManagedWebRTCRelayMode_MANAGED_WEBRTC_RELAY_MODE_SMART_ROUTE:
		return RelaySmart
	default:
		return ""
	}
}

func mapWireCredentialKind(kind remoteauthpb.EndpointCredentialKind) CredentialKind {
	switch kind {
	case remoteauthpb.EndpointCredentialKind_ENDPOINT_CREDENTIAL_KIND_SSH_AGENT:
		return CredentialSSHAgent
	case remoteauthpb.EndpointCredentialKind_ENDPOINT_CREDENTIAL_KIND_SSH_PRIVATE_KEY:
		return CredentialSSHPrivateKey
	case remoteauthpb.EndpointCredentialKind_ENDPOINT_CREDENTIAL_KIND_SSH_PASSWORD:
		return CredentialSSHPassword
	case remoteauthpb.EndpointCredentialKind_ENDPOINT_CREDENTIAL_KIND_CAPABILITY_GRANT:
		return CredentialCapabilityGrant
	case remoteauthpb.EndpointCredentialKind_ENDPOINT_CREDENTIAL_KIND_CLOUD_PROFILE:
		return CredentialCloudProfile
	default:
		return ""
	}
}

func mapWireSource(source remoteauthpb.EndpointSource) EndpointSource {
	switch source {
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_LOCAL:
		return SourceLocal
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_CLOUD:
		return SourceCloud
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_BOOTSTRAP:
		return SourceBootstrap
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_MANUAL:
		return SourceManual
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_SHARE:
		return SourceShare
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_LAN:
		return SourceLAN
	case remoteauthpb.EndpointSource_ENDPOINT_SOURCE_USER:
		return SourceUser
	default:
		return ""
	}
}
