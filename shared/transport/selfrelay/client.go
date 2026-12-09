package selfrelay

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

// APIError represents an HTTP error returned by a self-hosted relay server.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return fmt.Sprintf("selfrelay: HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("selfrelay: HTTP %d", e.StatusCode)
}

// ClientConfig configures a strictly single-endpoint self-hosted relay client.
// By product design, only ONE relay URL is supported (no multi-relay pools).
type ClientConfig struct {
	// SignalURL is the single self-hosted relay signaling base URL
	// (e.g. "https://relay.example.com:41103" or "http://127.0.0.1:41103").
	SignalURL string

	// Secret is the Bearer authentication secret matching the relay server's
	// --secret flag.
	Secret string

	// HTTPClient optionally overrides the default HTTP client (for example, to
	// supply custom TLS roots).
	HTTPClient *http.Client
}

// Client talks to a single self-hosted relay server for device registration,
// discovery, session allocation, long-poll delivery, and unrestricted QUIC
// session establishment.
type Client struct {
	baseURL    string
	secret     string
	httpClient *http.Client
}

// NewClient validates and constructs a single-relay Client.
func NewClient(cfg ClientConfig) (*Client, error) {
	rawURL := strings.TrimSpace(cfg.SignalURL)
	if rawURL == "" {
		return nil, errors.New("selfrelay: signal URL is required")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("selfrelay: invalid signal URL %q", rawURL)
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{
		baseURL:    strings.TrimRight(parsed.String(), "/"),
		secret:     cfg.Secret,
		httpClient: httpClient,
	}, nil
}

// SignalURL returns the single configured relay signaling base URL.
func (c *Client) SignalURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// RegisterDevice registers or refreshes a daemon on the self-hosted relay.
func (c *Client) RegisterDevice(ctx context.Context, req RegisterDeviceRequest) (DeviceInfo, error) {
	var resp RegisterDeviceResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/devices/register", req, &resp); err != nil {
		return DeviceInfo{}, err
	}
	return resp.Device, nil
}

// ListDevices returns currently online registered devices on this relay.
func (c *Client) ListDevices(ctx context.Context) (ListDevicesResponse, error) {
	var resp ListDevicesResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/devices", nil, &resp); err != nil {
		return ListDevicesResponse{}, err
	}
	return resp, nil
}

// CreateSession allocates a new unrestricted relay session targeting deviceID.
func (c *Client) CreateSession(ctx context.Context, req CreateSessionRequest) (CreateSessionResponse, error) {
	var resp CreateSessionResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/sessions", req, &resp); err != nil {
		return CreateSessionResponse{}, err
	}
	return resp, nil
}

// PollSessions long-polls the relay for pending sessions assigned to deviceID.
func (c *Client) PollSessions(ctx context.Context, deviceID string, timeout time.Duration) ([]PendingSession, error) {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil, errors.New("selfrelay: device_id is required")
	}
	path := "/v1/devices/" + url.PathEscape(deviceID) + "/poll"
	if timeout >= 0 {
		path += "?timeout_ms=" + strconv.FormatInt(timeout.Milliseconds(), 10)
	}
	var resp PollResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Sessions, nil
}

// DialQUIC opens an unrestricted client QUIC session over the allocated
// self-hosted UDP relay session. RelayRestricted is always false and bitrate
// caps are always 0 (unlimited).
func (c *Client) DialQUIC(
	ctx context.Context,
	sess CreateSessionResponse,
	cfg quictransport.PacketConnDialConfig,
) (*quictransport.Session, error) {
	relayAddr, err := parseLiteralUDPAddr(sess.RelayEndpoint)
	if err != nil {
		return nil, err
	}
	tok, err := DecodeTokenHex(sess.ClientToken)
	if err != nil {
		return nil, err
	}
	pc, err := openRelayUDPSocket(relayAddr)
	if err != nil {
		return nil, err
	}
	relayConn := udprelay.NewConn(pc, relayAddr, tok, tok, udprelay.ConnConfig{})
	cfg.CloseConnOnClose = true
	cfg.RelayRestricted = false
	cfg.AllowDesktop = true
	cfg.AllowFileTransfer = true
	cfg.InitialBitrateCapBPS = 0
	cfg.MaxBitrateCapBPS = 0
	qs, err := quictransport.DialPacketConn(ctx, relayConn, relayConn.PeerAddr(), cfg)
	if err != nil {
		_ = relayConn.Close()
		return nil, err
	}
	return qs, nil
}

// AcceptQUIC accepts an unrestricted daemon QUIC session over a polled
// self-hosted UDP relay session. RelayRestricted is always false and bitrate
// caps are always 0 (unlimited).
func (c *Client) AcceptQUIC(
	ctx context.Context,
	pending PendingSession,
	cert tls.Certificate,
	cfg quictransport.PacketConnListenConfig,
) (*quictransport.Session, error) {
	relayAddr, err := parseLiteralUDPAddr(pending.RelayEndpoint)
	if err != nil {
		return nil, err
	}
	tok, err := DecodeTokenHex(pending.DaemonToken)
	if err != nil {
		return nil, err
	}
	pc, err := openRelayUDPSocket(relayAddr)
	if err != nil {
		return nil, err
	}
	relayConn := udprelay.NewConn(pc, relayAddr, tok, tok, udprelay.ConnConfig{})
	cfg.CloseConnOnClose = true
	cfg.RelayRestricted = false
	cfg.AllowDesktop = true
	cfg.AllowFileTransfer = true
	cfg.InitialBitrateCapBPS = 0
	cfg.MaxBitrateCapBPS = 0
	qs, err := quictransport.ListenSinglePacketConn(ctx, relayConn, cert, cfg)
	if err != nil {
		_ = relayConn.Close()
		return nil, err
	}
	return qs, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, respOut any) error {
	if c == nil {
		return errors.New("selfrelay: nil client")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("selfrelay: marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &errBody)
		return &APIError{StatusCode: resp.StatusCode, Message: errBody.Error}
	}
	if respOut != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, respOut); err != nil {
			return fmt.Errorf("selfrelay: decode response: %w", err)
		}
	}
	return nil
}

func parseLiteralUDPAddr(endpoint string) (*net.UDPAddr, error) {
	ap, err := netip.ParseAddrPort(strings.TrimSpace(endpoint))
	if err != nil || !ap.IsValid() || ap.Port() == 0 {
		return nil, fmt.Errorf("selfrelay: invalid literal UDP endpoint %q", endpoint)
	}
	addr := ap.Addr().Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" {
		return nil, fmt.Errorf("selfrelay: invalid literal UDP IP in %q", endpoint)
	}
	return net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, ap.Port())), nil
}

func openRelayUDPSocket(relayAddr *net.UDPAddr) (net.PacketConn, error) {
	network := "udp4"
	if relayAddr.IP != nil && relayAddr.IP.To4() == nil {
		network = "udp6"
	}
	conn, err := net.ListenPacket(network, ":0")
	if err != nil {
		return nil, err
	}
	if uc, ok := conn.(*net.UDPConn); ok {
		netpath.TuneUDPBuffers(uc)
		netpath.DisableUDPConnReset(uc)
	}
	return conn, nil
}
