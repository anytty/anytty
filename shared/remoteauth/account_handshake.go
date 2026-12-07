package remoteauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/transport"
	"google.golang.org/protobuf/proto"
)

// AccountAttestationClaims is the daemon-verified account binding used to issue
// a local persistent grant.
type AccountAttestationClaims struct {
	AccountID       string
	DaemonID        string
	ClientPublicKey ed25519.PublicKey
}

// AccountAttestationVerifier verifies a Controller-signed same-account
// attestation. Implementations must check the local enrollment account and
// daemon ID; this interface never trusts the client's asserted account.
type AccountAttestationVerifier interface {
	VerifyAccountDeviceAttestation(ctx context.Context, attestation *cloudv1.AccountDeviceAttestation, clientPublicKey ed25519.PublicKey) (AccountAttestationClaims, error)
}

// ClientAccountRequest is the client-side input for one same-account first
// connection. The Controller attestation is short-lived and is not stored as a
// long-term credential; only the daemon-signed Grant is persisted.
type ClientAccountRequest struct {
	ExpectedDeviceID          string
	ExpectedDeviceFingerprint string
	Attestation               *cloudv1.AccountDeviceAttestation
	ClientLabel               string
	// Product is the official anytty.cloud.v1.ClientProduct of this client.
	// AccountOpen rejects UNSPECIFIED/unknown values before signing.
	Product        cloudv1.ClientProduct
	Identity       ClientAccessIdentity
	Signer         ClientAccessSigner
	ChannelBinding ChannelBinding
}

// ClientAccountResult is the daemon-issued persistent grant projection.
type ClientAccountResult struct {
	Grant                 string
	GrantID               string
	SubjectKeyFingerprint string
	Policy                AccessPolicy
	ExpiresAt             time.Time
	// CloudRouteGrant and CloudEdgeLocator are both empty or both non-empty.
	CloudRouteGrant  []byte
	CloudEdgeLocator []byte
	// AccountRoute is the daemon's public Direct/LAN and Cloud route projection.
	// Its identity is verified against the DeviceHello daemon before returning.
	AccountRoute *remoteauthpb.AccountRouteProjection
	// DevicePublicKey is the verified daemon DeviceIdentity public key from
	// DeviceHello. Clients use it to verify the returned CloudRouteGrant.
	DevicePublicKey []byte
}

// ClientAccountHandshake executes AccountOpen and verifies the daemon Grant.
type ClientAccountHandshake struct {
	Random io.Reader
	Now    func() time.Time
}

func (handshake ClientAccountHandshake) Join(ctx context.Context, connection transport.Transport, request ClientAccountRequest) (ClientAccountResult, error) {
	if connection == nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "account transport is nil", nil)
	}
	if request.Attestation == nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID, "account attestation is nil", nil)
	}
	if !validClientProduct(uint32(request.Product)) {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "account client product is invalid", nil)
	}
	if err := validateClientSigner(request.Identity, request.Signer); err != nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_SUBJECT_KEY_MISMATCH, "account ClientAccessIdentity is invalid", err)
	}
	if err := request.ChannelBinding.Validate(); err != nil {
		return ClientAccountResult{}, err
	}
	attestationPayload, err := (proto.MarshalOptions{Deterministic: true}).Marshal(request.Attestation)
	if err != nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID, "encode account attestation", err)
	}
	helloEnvelope, err := receiveAuthEnvelope(ctx, connection)
	if err != nil {
		return ClientAccountResult{}, err
	}
	hello := helloEnvelope.GetDeviceHello()
	if hello == nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "daemon did not start with DeviceHello", nil)
	}
	if err := verifyDeviceHello(helloEnvelope.GetAuthSessionId(), hello, request.ExpectedDeviceID, request.ExpectedDeviceFingerprint, request.ChannelBinding, handshake.now()); err != nil {
		return ClientAccountResult{}, err
	}
	clientNonce, err := randomBytes(handshake.random(), authNonceBytes)
	if err != nil {
		return ClientAccountResult{}, err
	}
	proof, err := signClientProof(ctx, request.Identity, request.Signer, remoteauthpb.AuthOpenKind_AUTH_OPEN_KIND_ACCOUNT,
		attestationPayload, helloEnvelope.GetAuthSessionId(), hello.GetServerNonce(), clientNonce, request.ChannelBinding)
	if err != nil {
		return ClientAccountResult{}, err
	}
	if err := sendAuthEnvelope(ctx, connection, &remoteauthpb.AuthEnvelope{
		Protocol: AuthProtocol, Version: AuthVersion, AuthSessionId: helloEnvelope.GetAuthSessionId(),
		Payload: &remoteauthpb.AuthEnvelope_AccountOpen{AccountOpen: &remoteauthpb.AccountOpen{
			Attestation: attestationPayload, ClientPublicKey: append([]byte(nil), request.Identity.PublicKey...),
			ClientLabel: strings.TrimSpace(request.ClientLabel), ClientNonce: clientNonce, Proof: proof,
			ClientProduct: uint32(request.Product),
		}},
	}); err != nil {
		return ClientAccountResult{}, err
	}
	response, err := receiveAuthEnvelope(ctx, connection)
	if err != nil {
		return ClientAccountResult{}, err
	}
	if err := validateResultSession(response, helloEnvelope.GetAuthSessionId()); err != nil {
		return ClientAccountResult{}, err
	}
	if rejected := response.GetCapabilityRejected(); rejected != nil {
		return ClientAccountResult{}, rejectionError(rejected)
	}
	accepted := response.GetCapabilityAccepted()
	if accepted == nil || strings.TrimSpace(accepted.GetGrant()) == "" {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "daemon did not return an account grant", nil)
	}
	claims, err := Verify(accepted.GetGrant(), request.ExpectedDeviceFingerprint, handshake.now(), nil)
	if err != nil {
		return ClientAccountResult{}, mapGrantError(err)
	}
	if claims.SubjectKeyFingerprint != request.Identity.Fingerprint || accepted.GetGrantId() != claims.GrantID ||
		accepted.GetSubjectKeyFingerprint() != claims.SubjectKeyFingerprint || !accessPolicyMatches(accepted.GetPolicy(), claims.Policy) {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_MISMATCH, "daemon account grant subject or policy is invalid", nil)
	}
	if _, _, err := validateClientAccountRouteMaterial(accepted, request.ExpectedDeviceID, request.ExpectedDeviceFingerprint, hello.GetDevicePublicKey()); err != nil {
		return ClientAccountResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "daemon account route material is invalid", err)
	}
	return ClientAccountResult{
		Grant: accepted.GetGrant(), GrantID: claims.GrantID, SubjectKeyFingerprint: claims.SubjectKeyFingerprint, Policy: claims.Policy, ExpiresAt: claims.ExpiresAt,
		CloudRouteGrant: append([]byte(nil), accepted.GetCloudRouteGrant()...), CloudEdgeLocator: append([]byte(nil), accepted.GetCloudEdgeLocator()...),
		AccountRoute: cloneAccountRouteProjection(accepted.GetAccountRoute()), DevicePublicKey: append([]byte(nil), hello.GetDevicePublicKey()...),
	}, nil
}

func cloneAccountRouteProjection(projection *remoteauthpb.AccountRouteProjection) *remoteauthpb.AccountRouteProjection {
	if projection == nil {
		return nil
	}
	return proto.Clone(projection).(*remoteauthpb.AccountRouteProjection)
}

func (handshake ClientAccountHandshake) random() io.Reader {
	if handshake.Random != nil {
		return handshake.Random
	}
	return rand.Reader
}

func (handshake ClientAccountHandshake) now() time.Time {
	if handshake.Now != nil {
		return handshake.Now().UTC()
	}
	return time.Now().UTC()
}

func (handshake ServerHandshake) acceptAccount(ctx context.Context, connection transport.Transport, authSessionID string, serverNonce []byte, binding ChannelBinding, now time.Time, open *remoteauthpb.AccountOpen) (ServerHandshakeResult, error) {
	if handshake.Account == nil {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID, "account pairing is not configured", nil)
	}
	if open == nil || len(open.GetAttestation()) == 0 || len(open.GetClientPublicKey()) != ed25519.PublicKeySize || len(open.GetClientNonce()) != authNonceBytes || len(open.GetProof()) != ed25519.SignatureSize {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "client did not send a valid AccountOpen", nil)
	}
	if !validClientProduct(open.GetClientProduct()) {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_PROTOCOL, "client sent an invalid account product", nil)
	}
	attestation := &cloudv1.AccountDeviceAttestation{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(open.GetAttestation(), attestation); err != nil {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID, "account attestation is malformed", err)
	}
	clientPublicKey := ed25519.PublicKey(open.GetClientPublicKey())
	verified, err := handshake.Account.VerifyAccountDeviceAttestation(ctx, attestation, clientPublicKey)
	if err != nil {
		code := remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID
		if errors.Is(err, ErrAccountMismatch) {
			code = remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_MISMATCH
		}
		return ServerHandshakeResult{}, newHandshakeError(code, "account attestation verification failed", err)
	}
	if verified.AccountID != attestation.GetAccountId() || verified.DaemonID == "" || verified.DaemonID != attestation.GetDaemonId() || !bytes.Equal(verified.ClientPublicKey, clientPublicKey) {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ACCOUNT_MISMATCH, "account attestation claims do not match this daemon or client", nil)
	}
	canonical, err := ClientProofSigningBytes(remoteauthpb.AuthOpenKind_AUTH_OPEN_KIND_ACCOUNT, open.GetAttestation(), clientPublicKey, authSessionID, serverNonce, open.GetClientNonce(), binding)
	if err != nil || !ed25519.Verify(clientPublicKey, canonical, open.GetProof()) {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_CAPABILITY_PROOF_INVALID, "account proof does not match current challenge", err)
	}
	policy := AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginAccountAttested, ManageAccess: false}
	result, err := handshake.AccessStore.IssuePersistentGrantForProduct(clientPublicKey, open.GetClientLabel(), policy, 90*24*time.Hour, open.GetClientProduct(), now)
	if err != nil {
		return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_INTERNAL, "issue account persistent grant", err)
	}
	claims, err := Verify(result.Grant, handshake.Identity.Fingerprint, now, handshake.AccessStore)
	if err != nil {
		_, _ = handshake.AccessStore.RevokeGrant(result.GrantID)
		return ServerHandshakeResult{}, mapGrantError(err)
	}
	if len(result.CloudRouteGrant) != 0 {
		if _, err := decodeAccountEdgeLocator(result.CloudEdgeLocator); err != nil {
			_, _ = handshake.AccessStore.RevokeGrant(result.GrantID)
			return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_INTERNAL, "account Edge locator is invalid", err)
		}
	}
	if result.AccountRoute != nil {
		if err := validateAccountRouteProjection(result.AccountRoute, handshake.Identity.DeviceID, handshake.Identity.Fingerprint, handshake.Identity.PublicKey); err != nil {
			_, _ = handshake.AccessStore.RevokeGrant(result.GrantID)
			return ServerHandshakeResult{}, newHandshakeError(remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_INTERNAL, "account route projection is invalid", err)
		}
	}
	if err := sendAuthEnvelope(ctx, connection, &remoteauthpb.AuthEnvelope{
		Protocol: AuthProtocol, Version: AuthVersion, AuthSessionId: authSessionID,
		Payload: &remoteauthpb.AuthEnvelope_CapabilityAccepted{CapabilityAccepted: &remoteauthpb.CapabilityAccepted{
			GrantId: claims.GrantID, Policy: accessPolicyToProto(claims.Policy), SubjectKeyFingerprint: claims.SubjectKeyFingerprint, Grant: result.Grant,
			CloudRouteGrant: append([]byte(nil), result.CloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), result.CloudEdgeLocator...),
			AccountRoute: cloneAccountRouteProjection(result.AccountRoute),
		}},
	}); err != nil {
		_, _ = handshake.AccessStore.RevokeGrant(result.GrantID)
		return ServerHandshakeResult{}, err
	}
	return ServerHandshakeResult{Mode: ServerHandshakeModeCapability, Claims: claims}, nil
}
