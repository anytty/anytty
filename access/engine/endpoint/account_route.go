package endpoint

import (
	"fmt"
	"strings"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
)

// AccountRoutesFromProjection converts the daemon's AccountOpen public route
// projection into client registry routes. The caller must still bind the
// capability credential ref and merge by DaemonIdentity. Local Unix routes are
// never portable and are rejected here.
func AccountRoutesFromProjection(projection *remoteauthpb.AccountRouteProjection) (DaemonIdentity, []AccessRoute, error) {
	if projection == nil || projection.GetIdentity() == nil {
		return DaemonIdentity{}, nil, connectionError(ErrorConfig, "account route projection identity is required")
	}
	wireIdentity := projection.GetIdentity()
	if err := validateWireIdentity(wireIdentity, false); err != nil {
		return DaemonIdentity{}, nil, err
	}
	identity := DaemonIdentity{DeviceID: wireIdentity.GetDeviceId(), DeviceFingerprint: wireIdentity.GetDeviceFingerprint()}
	if len(wireIdentity.GetDevicePublicKey()) != 0 && daemonPublicKeyFingerprint(wireIdentity.GetDevicePublicKey()) != identity.DeviceFingerprint {
		return DaemonIdentity{}, nil, connectionError(ErrorIdentityConflict, "account route projection public key does not match device_fingerprint")
	}
	routes := make([]AccessRoute, 0, len(projection.GetRoutes()))
	seen := make(map[RouteID]struct{}, len(projection.GetRoutes()))
	for _, wireRoute := range projection.GetRoutes() {
		if wireRoute == nil {
			return DaemonIdentity{}, nil, connectionError(ErrorConfig, "account route projection contains an empty route")
		}
		if wireRoute.GetLocalUnix() != nil {
			return DaemonIdentity{}, nil, connectionError(ErrorConfig, "account route projection cannot advertise a local-unix route")
		}
		if strings.TrimSpace(wireRoute.GetCredentialRef()) != "" {
			return DaemonIdentity{}, nil, connectionError(ErrorConfig, "account route projection cannot carry a client credential ref")
		}
		route, err := accessRouteFromWire(wireRoute, wireRoute.GetEnabled())
		if err != nil {
			return DaemonIdentity{}, nil, err
		}
		route.Source = SourceCloud
		route.PolicySource = SourceCloud
		route = route.withDefaults()
		if err := route.Validate(identity); err != nil {
			return DaemonIdentity{}, nil, fmt.Errorf("account route projection: %w", err)
		}
		if _, duplicate := seen[route.ID]; duplicate {
			return DaemonIdentity{}, nil, connectionError(ErrorRouteConflict, "account route projection repeats route_id %q", route.ID)
		}
		seen[route.ID] = struct{}{}
		routes = append(routes, route)
	}
	return identity, routes, nil
}
