// Package selfrelay implements AnyTTY's open-source single-endpoint
// self-hosted UDP relay and lightweight HTTP/JSON signaling server.
//
// Unlike the multi-tenant official Cloud Relay, a self-hosted relay has ZERO
// rate limits, ZERO concurrency limits, and ZERO feature restrictions
// (RelayRestricted() == false). By design, its client targets strictly one
// self-hosted relay endpoint.
package selfrelay

import (
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/anytty/anytty/shared/transport/udprelay"
)

const (
	// DefaultListenAddr is the default UDP listen address for fixed-header QUIC
	// relay forwarding and RFC 5389 STUN Binding responses.
	DefaultListenAddr = ":41102"
	// DefaultSignalListenAddr is the default TCP HTTP(S) listen address for
	// authenticated device discovery and session signaling.
	DefaultSignalListenAddr = ":41103"

	// DefaultDeviceTTL is the default registration TTL for online daemons.
	DefaultDeviceTTL = 60 * time.Second
	// DefaultSessionTTL is the default lifetime for a self-hosted relay session.
	DefaultSessionTTL = 12 * time.Hour
	// DefaultPollTimeout is the default long-poll wait duration for
	// GET /v1/devices/{id}/poll.
	DefaultPollTimeout = 25 * time.Second
)

// DeviceInfo describes an online daemon registered on this self-hosted relay.
type DeviceInfo struct {
	DeviceID     string    `json:"device_id"`
	Name         string    `json:"name,omitempty"`
	Candidates   []string  `json:"candidates,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// RegisterDeviceRequest registers or refreshes a daemon heartbeat.
type RegisterDeviceRequest struct {
	DeviceID   string   `json:"device_id"`
	Name       string   `json:"name,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	TTLSeconds int      `json:"ttl_seconds,omitempty"`
}

// RegisterDeviceResponse acknowledges a device registration/heartbeat.
type RegisterDeviceResponse struct {
	Device DeviceInfo `json:"device"`
}

// ListDevicesResponse lists currently online registered devices and the
// advertised UDP relay endpoint.
type ListDevicesResponse struct {
	Devices       []DeviceInfo `json:"devices"`
	RelayEndpoint string       `json:"relay_endpoint"`
}

// CreateSessionRequest requests a new unrestricted UDP relay session to an
// online registered daemon.
type CreateSessionRequest struct {
	DeviceID   string `json:"device_id"`
	ClientID   string `json:"client_id,omitempty"`
	TTLSeconds int    `json:"ttl_seconds,omitempty"`
}

// CreateSessionResponse returns the client's 16-byte relay token (hex-encoded)
// and the literal UDP relay endpoint.
type CreateSessionResponse struct {
	SessionID     string    `json:"session_id"`
	DeviceID      string    `json:"device_id"`
	RelayEndpoint string    `json:"relay_endpoint"`
	ClientToken   string    `json:"client_token"`
	ExpiresAt     time.Time `json:"expires_at"`
}

// PendingSession is delivered to a daemon polling GET /v1/devices/{id}/poll.
type PendingSession struct {
	SessionID     string    `json:"session_id"`
	DeviceID      string    `json:"device_id"`
	ClientID      string    `json:"client_id,omitempty"`
	RelayEndpoint string    `json:"relay_endpoint"`
	DaemonToken   string    `json:"daemon_token"`
	ExpiresAt     time.Time `json:"expires_at"`
}

// PollResponse returns any pending relay sessions waiting for the daemon.
type PollResponse struct {
	Sessions []PendingSession `json:"sessions"`
}

// EncodeTokenHex encodes a 16-byte udprelay token as lowercase hex.
func EncodeTokenHex(tok [udprelay.TokenSize]byte) string {
	return hex.EncodeToString(tok[:])
}

// DecodeTokenHex decodes a 32-character hex string into a non-zero 16-byte
// udprelay token.
func DecodeTokenHex(raw string) ([udprelay.TokenSize]byte, error) {
	var tok [udprelay.TokenSize]byte
	raw = strings.TrimSpace(raw)
	if len(raw) != udprelay.TokenSize*2 {
		return tok, errors.New("selfrelay: relay token must be 32 hex characters")
	}
	decoded, err := hex.DecodeString(raw)
	if err != nil || len(decoded) != udprelay.TokenSize {
		return tok, errors.New("selfrelay: invalid hex relay token")
	}
	copy(tok[:], decoded)
	var zero [udprelay.TokenSize]byte
	if tok == zero {
		return tok, errors.New("selfrelay: relay token must be non-zero")
	}
	return tok, nil
}
