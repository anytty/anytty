// Package protocol defines the stable Cloud wire contract shared by clients,
// terminal pools, and the proprietary AnyTTY Cloud services.
package protocol

import "time"

const (
	AgentGatewayVersion  uint32 = 4
	ClientGatewayVersion uint32 = 3
	// RelayUsageReportInterval and RelayConcurrencyStaleAfter are one shared
	// liveness contract for Edge snapshots and Controller expiry.
	RelayUsageReportInterval   = time.Minute
	RelayConcurrencyStaleAfter = 3 * RelayUsageReportInterval

	DaemonBlockedCode = "DAEMON_BLOCKED"
	DaemonDeletedCode = "DAEMON_DELETED"

	// CloudTransportQUICPunchV1 identifies direct QUIC over punched UDP.
	CloudTransportQUICPunchV1 = "quic-punch-v1"
	// CloudTransportQUICRelayV1 identifies QUIC over the fixed-header UDP relay.
	CloudTransportQUICRelayV1 = "quic-relay-v1"
	// CloudTransportWebRTCV1 identifies the legacy WebRTC ICE / DataChannel transport.
	CloudTransportWebRTCV1 = "webrtc-v1"
)
