package remoteauth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/proto"
)

// accountRouteSchemaVersion mirrors endpoint.RouteConfigVersion without
// importing the higher-level access/engine package from shared/remoteauth.
const accountRouteSchemaVersion uint32 = 1

const (
	maxAccountRouteLabelBytes    = 128
	maxAccountRoutePlatformBytes = 64
)

// validClientProduct reports whether product is one of the official
// anytty.cloud.v1.ClientProduct values that may request Cloud route material.
// UNSPECIFIED is intentionally rejected: AccountOpen must declare a real client
// product, while the existing pairing path keeps its CLI normalization.
func validClientProduct(product uint32) bool {
	return product >= uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_TUI) &&
		product <= uint32(cloudv1.ClientProduct_CLIENT_PRODUCT_DESKTOP_GUI)
}

func encodeAccountRouteProjection(projection *remoteauthpb.AccountRouteProjection) ([]byte, error) {
	if projection == nil {
		return nil, nil
	}
	payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(projection)
	if err != nil {
		return nil, fmt.Errorf("encode account route projection: %w", err)
	}
	return payload, nil
}

func decodeAccountRouteProjection(payload []byte) (*remoteauthpb.AccountRouteProjection, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	projection := &remoteauthpb.AccountRouteProjection{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, projection); err != nil {
		return nil, fmt.Errorf("decode account route projection: %w", err)
	}
	return projection, nil
}

// validateAccountRouteProjection accepts only a projection for the expected
// daemon. An empty route list is valid (for example when Cloud is quota-limited
// and Direct is disabled), but every advertised route must be structurally safe
// for the D2d client adapter to persist.
func validateAccountRouteProjection(projection *remoteauthpb.AccountRouteProjection, expectedDeviceID, expectedFingerprint string, expectedPublicKey ed25519.PublicKey) error {
	if projection == nil {
		return fmt.Errorf("account route projection is missing")
	}
	identity := projection.GetIdentity()
	if identity == nil || strings.TrimSpace(expectedDeviceID) == "" || strings.TrimSpace(expectedFingerprint) == "" {
		return fmt.Errorf("account route projection identity is missing")
	}
	if identity.GetDeviceId() != expectedDeviceID || identity.GetDeviceFingerprint() != expectedFingerprint {
		return fmt.Errorf("account route projection claims another daemon")
	}
	if len(identity.GetDevicePublicKey()) != 0 {
		if len(identity.GetDevicePublicKey()) != ed25519.PublicKeySize {
			return fmt.Errorf("account route projection device public key is invalid")
		}
		publicKey := ed25519.PublicKey(identity.GetDevicePublicKey())
		if Fingerprint(publicKey) != expectedFingerprint {
			return fmt.Errorf("account route projection device public key does not match fingerprint")
		}
		if len(expectedPublicKey) != 0 && !bytes.Equal(publicKey, expectedPublicKey) {
			return fmt.Errorf("account route projection device public key does not match daemon")
		}
	}
	if label := projection.GetSuggestedLabel(); label != "" {
		if _, err := normalizePairingLabel(label, "account route label"); err != nil {
			return err
		}
	}
	if platform := projection.GetPlatform(); platform != "" {
		if !utf8.ValidString(platform) || len(platform) > maxAccountRoutePlatformBytes {
			return fmt.Errorf("account route platform is invalid")
		}
		for _, character := range platform {
			if unicode.IsControl(character) || unicode.IsSpace(character) {
				return fmt.Errorf("account route platform must not contain whitespace or control characters")
			}
		}
	}
	for _, route := range projection.GetRoutes() {
		if err := validateAccountRouteConfig(route, expectedDeviceID); err != nil {
			return err
		}
	}
	return nil
}

func validateAccountRouteConfig(route *remoteauthpb.EndpointRouteConfigV1, expectedDeviceID string) error {
	if route == nil || route.GetSchemaVersion() != accountRouteSchemaVersion || strings.TrimSpace(route.GetRouteId()) == "" {
		return fmt.Errorf("account route config is incomplete")
	}
	if strings.TrimSpace(route.GetCredentialRef()) != "" {
		return fmt.Errorf("account route config must not carry a client credential ref")
	}
	switch payload := route.GetRoute().(type) {
	case *remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp:
		direct := payload.DirectWebrtcTcp
		if direct == nil || len(direct.GetSignalingAddresses()) == 0 || len(direct.GetIceTcpAddresses()) == 0 {
			return fmt.Errorf("account Direct route has no signaling or ICE-TCP address")
		}
		for _, address := range append(append([]string(nil), direct.GetSignalingAddresses()...), direct.GetIceTcpAddresses()...) {
			if err := validateAccountRouteAddress(address); err != nil {
				return err
			}
		}
		if serverName := strings.TrimSpace(direct.GetServerName()); serverName != "" && strings.ContainsAny(serverName, "\r\n\t ") {
			return fmt.Errorf("account Direct route server name is invalid")
		}
	case *remoteauthpb.EndpointRouteConfigV1_SshWebrtcTcp:
		ssh := payload.SshWebrtcTcp
		if ssh == nil || strings.TrimSpace(ssh.GetHost()) == "" || ssh.GetPort() == 0 {
			return fmt.Errorf("account SSH route is incomplete")
		}
		if strings.ContainsAny(ssh.GetHost(), "\r\n\t ") {
			return fmt.Errorf("account SSH route host is invalid")
		}
		if strings.TrimSpace(ssh.GetRemoteSignalingAddress()) != "" {
			if err := validateAccountRouteAddress(ssh.GetRemoteSignalingAddress()); err != nil {
				return err
			}
		}
		if strings.TrimSpace(ssh.GetRemoteIceTcpAddress()) != "" {
			if err := validateAccountRouteAddress(ssh.GetRemoteIceTcpAddress()); err != nil {
				return err
			}
		}
	case *remoteauthpb.EndpointRouteConfigV1_ManagedWebrtc:
		managed := payload.ManagedWebrtc
		if managed == nil || managed.GetTargetDeviceId() != expectedDeviceID {
			return fmt.Errorf("account managed route targets another daemon")
		}
	case *remoteauthpb.EndpointRouteConfigV1_LocalUnix:
		return fmt.Errorf("account route projection cannot advertise a local Unix route")
	default:
		return fmt.Errorf("account route projection has an unknown route kind")
	}
	return nil
}

func validateAccountRouteAddress(value string) error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(value))
	host = strings.TrimSpace(host)
	if err != nil || host == "" {
		return fmt.Errorf("account route address %q is invalid", value)
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		return fmt.Errorf("account route address %q is a wildcard address", value)
	}
	number, err := strconv.ParseUint(strings.TrimSpace(port), 10, 16)
	if err != nil || number == 0 {
		return fmt.Errorf("account route address %q has an invalid port", value)
	}
	return nil
}

// decodeAccountEdgeLocator validates the public Edge locator delivered by
// AccountOpen. CloudRouteGrant signature verification stays in the D2d client
// adapter to avoid importing cloud/ticket from shared/remoteauth.
func decodeAccountEdgeLocator(payload []byte) (*cloudv1.EdgeLocator, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	locator := &cloudv1.EdgeLocator{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, locator); err != nil {
		return nil, fmt.Errorf("decode account Edge locator: %w", err)
	}
	if strings.TrimSpace(locator.GetEdgeId()) == "" || strings.TrimSpace(locator.GetPublicEndpoint()) == "" ||
		strings.TrimSpace(locator.GetServerName()) == "" || len(locator.GetCaCertificatePem()) == 0 {
		return nil, fmt.Errorf("account Edge locator is incomplete")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(locator.GetCaCertificatePem()) {
		return nil, fmt.Errorf("account Edge locator CA certificate is invalid")
	}
	return locator, nil
}

// validateClientAccountRouteMaterial enforces the AccountOpen response contract:
// Cloud grant and locator are an inseparable pair, and an AccountRoute
// projection may only describe the daemon that completed DeviceHello.
func validateClientAccountRouteMaterial(accepted *remoteauthpb.CapabilityAccepted, expectedDeviceID, expectedDeviceFingerprint string, expectedDevicePublicKey []byte) (*cloudv1.EdgeLocator, *remoteauthpb.AccountRouteProjection, error) {
	if accepted == nil {
		return nil, nil, fmt.Errorf("account response is missing")
	}
	if (len(accepted.GetCloudRouteGrant()) == 0) != (len(accepted.GetCloudEdgeLocator()) == 0) {
		return nil, nil, fmt.Errorf("account Cloud route material is partial")
	}
	locator, err := decodeAccountEdgeLocator(accepted.GetCloudEdgeLocator())
	if err != nil {
		return nil, nil, err
	}
	if accepted.GetAccountRoute() == nil {
		return locator, nil, nil
	}
	var expectedPublicKey ed25519.PublicKey
	if len(expectedDevicePublicKey) != 0 {
		if len(expectedDevicePublicKey) != ed25519.PublicKeySize {
			return nil, nil, fmt.Errorf("account expected device public key is invalid")
		}
		expectedPublicKey = ed25519.PublicKey(expectedDevicePublicKey)
	}
	if err := validateAccountRouteProjection(accepted.GetAccountRoute(), expectedDeviceID, expectedDeviceFingerprint, expectedPublicKey); err != nil {
		return nil, nil, err
	}
	if accountRouteProjectionHasManagedRoute(accepted.GetAccountRoute()) && len(accepted.GetCloudRouteGrant()) == 0 {
		return nil, nil, fmt.Errorf("account managed route lacks Cloud route material")
	}
	return locator, proto.Clone(accepted.GetAccountRoute()).(*remoteauthpb.AccountRouteProjection), nil
}

func accountRouteProjectionHasManagedRoute(projection *remoteauthpb.AccountRouteProjection) bool {
	if projection == nil {
		return false
	}
	for _, route := range projection.GetRoutes() {
		if route.GetManagedWebrtc() != nil {
			return true
		}
	}
	return false
}
