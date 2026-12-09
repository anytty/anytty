package account

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/netpath"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var (
	defaultTransportOnce sync.Once
	defaultTransport     *http.Transport
)

func defaultAccountTransport() *http.Transport {
	defaultTransportOnce.Do(func() {
		var transport *http.Transport
		if base, ok := http.DefaultTransport.(*http.Transport); ok && base != nil {
			transport = base.Clone()
		} else {
			transport = &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          32,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			}
		}
		// Route HTTPS account requests through netpath.Default so mobile
		// platforms (notably Android without /etc/resolv.conf) resolve DNS and
		// bind sockets using the OS-reported active network paths.
		transport.DialContext = netpath.Default.DialContext
		defaultTransport = transport
	})
	return defaultTransport
}

const maxAccountResponseBytes = 1 << 20

// APIError is the stable Controller JSON error projection.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
}

func (err *APIError) Error() string {
	if err == nil {
		return "cloud account request failed"
	}
	message := strings.TrimSpace(err.Message)
	if message == "" {
		message = http.StatusText(err.StatusCode)
	}
	if err.Code != "" {
		return fmt.Sprintf("cloud account request failed: %s (%s)", message, err.Code)
	}
	return "cloud account request failed: " + message
}

// Client is the shared Controller HTTP client for optional account sessions.
// It never participates in Local, SSH, Direct, pairing, or assistant routes.
type Client struct {
	origin     *url.URL
	httpClient *http.Client
	now        func() time.Time
}

// NewClient validates the stable Controller web origin.
func NewClient(origin string) (*Client, error) {
	return NewClientWithHTTP(origin, nil)
}

// NewClientWithHTTP allows tests and embedders to provide a bounded HTTP client.
func NewClientWithHTTP(origin string, httpClient *http.Client) (*Client, error) {
	origin = strings.TrimSpace(origin)
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("cloud account origin must be an absolute HTTP origin")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return nil, fmt.Errorf("cloud account origin must use http or https")
	}
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return nil, fmt.Errorf("cloud account origin must use https outside loopback")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout:   30 * time.Second,
			Transport: defaultAccountTransport(),
		}
	}
	return &Client{origin: parsed, httpClient: httpClient, now: time.Now}, nil
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// BeginDeviceLogin starts the Device Code flow. The returned user code is
// displayed in the terminal and approved in an authenticated browser.
func (client *Client) BeginDeviceLogin(ctx context.Context, request *cloudv1.BeginDeviceLoginRequest) (*cloudv1.BeginDeviceLoginResponse, error) {
	response := &cloudv1.BeginDeviceLoginResponse{}
	if err := client.postProto(ctx, "/api/device/code", request, response); err != nil {
		return nil, err
	}
	if response.GetDeviceCode() == "" || response.GetUserCode() == "" || response.GetVerificationUri() == "" {
		return nil, fmt.Errorf("cloud Controller returned an incomplete Device Code response")
	}
	return response, nil
}

// PollDeviceLogin checks one approval state. The caller must respect the
// returned interval, especially for SLOW_DOWN.
func (client *Client) PollDeviceLogin(ctx context.Context, deviceCode string) (*cloudv1.PollDeviceLoginResponse, error) {
	response := &cloudv1.PollDeviceLoginResponse{}
	if err := client.postProto(ctx, "/api/device/token", &cloudv1.PollDeviceLoginRequest{DeviceCode: strings.TrimSpace(deviceCode)}, response); err != nil {
		return nil, err
	}
	return response, nil
}

// LoginWithPassword signs in with email/login and password via the native
// JSON endpoint that returns durable refresh credentials in the response body.
func (client *Client) LoginWithPassword(ctx context.Context, login, password string) (*cloudv1.LoginAccountResponse, error) {
	trimmedLogin := strings.TrimSpace(login)
	if trimmedLogin == "" || password == "" {
		return nil, fmt.Errorf("cloud account login and password are required")
	}
	response := &cloudv1.LoginAccountResponse{}
	if err := client.postProto(ctx, "/api/account/native-login", &cloudv1.LoginAccountRequest{
		Login:    trimmedLogin,
		Password: password,
	}, response); err != nil {
		return nil, err
	}
	if response.GetAccount() == nil || response.GetCredential() == nil || response.GetCredential().GetAccessToken() == "" || len(response.GetCredential().GetRefreshToken()) == 0 {
		return nil, fmt.Errorf("cloud Controller returned an incomplete login response")
	}
	return response, nil
}

// ApproveDeviceLogin approves or denies a pending CLI/desktop Device Code
// login on behalf of the currently authenticated account.
func (client *Client) ApproveDeviceLogin(ctx context.Context, accessToken, userCode string, allow bool) error {
	trimmedToken := strings.TrimSpace(accessToken)
	trimmedCode := strings.TrimSpace(userCode)
	if trimmedToken == "" || trimmedCode == "" {
		return fmt.Errorf("cloud account access token and user code are required")
	}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+trimmedToken)
	response := &cloudv1.ApproveDeviceLoginResponse{}
	return client.doProto(ctx, http.MethodPost, "/api/device/approve", header, &cloudv1.ApproveDeviceLoginRequest{
		UserCode: trimmedCode,
		Allow:    allow,
	}, response)
}

// Refresh rotates the durable refresh token and returns the new credential.
func (client *Client) Refresh(ctx context.Context, refreshToken []byte) (*cloudv1.RefreshAccountTokenResponse, error) {
	if len(refreshToken) == 0 {
		return nil, ErrSessionMalformed
	}
	response := &cloudv1.RefreshAccountTokenResponse{}
	if err := client.postProto(ctx, "/api/account/native-refresh", &cloudv1.RefreshAccountTokenRequest{
		RefreshToken: append([]byte(nil), refreshToken...),
	}, response); err != nil {
		return nil, err
	}
	if response.GetCredential() == nil || response.GetCredential().GetAccessToken() == "" || len(response.GetCredential().GetRefreshToken()) == 0 {
		return nil, fmt.Errorf("cloud Controller returned an incomplete refresh response")
	}
	return response, nil
}

// Current verifies the access token and returns the current account projection.
func (client *Client) Current(ctx context.Context, accessToken string) (*cloudv1.GetCurrentAccountResponse, error) {
	response := &cloudv1.GetCurrentAccountResponse{}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	if err := client.doProto(ctx, http.MethodGet, "/api/account/current", header, nil, response); err != nil {
		return nil, err
	}
	return response, nil
}

// ListDaemons returns the enrolled daemon devices owned by the current account.
func (client *Client) ListDaemons(ctx context.Context, accessToken string) (*cloudv1.ListDaemonsResponse, error) {
	response := &cloudv1.ListMyDaemonsResponse{}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	if err := client.doProto(ctx, http.MethodGet, "/api/daemons", header, nil, response); err != nil {
		return nil, err
	}
	return &cloudv1.ListDaemonsResponse{Daemons: response.GetDaemons()}, nil
}

// CreateMyDaemonEnrollment issues a one-time enrollment code for this account
// so an already signed-in CLI can enroll the local device without copy-pasting
// a code from the web console.
func (client *Client) CreateMyDaemonEnrollment(ctx context.Context, accessToken, daemonName string) (*cloudv1.CreateDaemonEnrollmentResponse, error) {
	response := &cloudv1.CreateDaemonEnrollmentResponse{}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	if err := client.doProto(ctx, http.MethodPost, "/api/daemons/enroll", header, &cloudv1.CreateMyDaemonEnrollmentRequest{
		DaemonName: strings.TrimSpace(daemonName),
	}, response); err != nil {
		return nil, err
	}
	if strings.TrimSpace(response.GetEnrollmentCode()) == "" {
		return nil, fmt.Errorf("cloud Controller returned an empty enrollment code")
	}
	return response, nil
}

// RequestAccountDeviceAttestation asks the Controller to attest that the
// current account owns the target daemon and the supplied client key.
func (client *Client) RequestAccountDeviceAttestation(ctx context.Context, accessToken, daemonID string, clientPublicKey ed25519.PublicKey) (*cloudv1.AccountDeviceAttestation, error) {
	if len(clientPublicKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("client public key is invalid")
	}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	response := &cloudv1.IssueAccountDeviceAttestationResponse{}
	if err := client.doProto(ctx, http.MethodPost, "/api/account/device-attestation", header, &cloudv1.IssueAccountDeviceAttestationRequest{
		DaemonId: strings.TrimSpace(daemonID), ClientPublicKey: append([]byte(nil), clientPublicKey...),
	}, response); err != nil {
		return nil, err
	}
	if response.GetAttestation() == nil {
		return nil, fmt.Errorf("cloud Controller returned no device attestation")
	}
	return response.GetAttestation(), nil
}

// GetCommerce returns the current account subscription and Relay/P2P entitlement.
func (client *Client) GetCommerce(ctx context.Context, accessToken string) (*cloudv1.GetAccountCommerceResponse, error) {
	response := &cloudv1.GetAccountCommerceResponse{}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	if err := client.doProto(ctx, http.MethodGet, "/api/commerce/me", header, nil, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Logout revokes the current refresh token (or all tokens when requested).
func (client *Client) Logout(ctx context.Context, accessToken string, all bool) error {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	response := &cloudv1.LogoutAccountResponse{}
	return client.doProto(ctx, http.MethodPost, "/api/account/logout", header, &cloudv1.LogoutAccountRequest{AllRefreshTokens: all}, response)
}

func (client *Client) postProto(ctx context.Context, path string, request proto.Message, response proto.Message) error {
	return client.doProto(ctx, http.MethodPost, path, nil, request, response)
}

func (client *Client) doProto(ctx context.Context, method, path string, header http.Header, request proto.Message, response proto.Message) error {
	if client == nil || client.origin == nil {
		return fmt.Errorf("cloud account client is unavailable")
	}
	endpoint := *client.origin
	endpoint.Path = strings.TrimRight(client.origin.Path, "/") + path
	endpoint.RawPath = ""
	var body io.Reader
	if request != nil {
		payload, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(request)
		if err != nil {
			return err
		}
		body = bytes.NewReader(payload)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return err
	}
	httpRequest.Header.Set("Accept", "application/json")
	if request != nil {
		httpRequest.Header.Set("Content-Type", "application/json")
	}
	for key, values := range header {
		for _, value := range values {
			httpRequest.Header.Add(key, value)
		}
	}
	result, err := client.httpClient.Do(httpRequest)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(result.Body, maxAccountResponseBytes+1))
	if err != nil {
		return err
	}
	if len(payload) > maxAccountResponseBytes {
		return fmt.Errorf("cloud account response is too large")
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return decodeAPIError(result, payload)
	}
	if response == nil || len(bytes.TrimSpace(payload)) == 0 {
		return nil
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(payload, response); err != nil {
		return fmt.Errorf("decode cloud account response: invalid JSON payload")
	}
	return nil
}

func decodeAPIError(response *http.Response, payload []byte) error {
	apiError := &APIError{StatusCode: response.StatusCode, RequestID: response.Header.Get("X-Request-ID")}
	var envelope struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	}
	if json.Unmarshal(payload, &envelope) == nil {
		apiError.Code = strings.TrimSpace(envelope.Code)
		apiError.Message = strings.TrimSpace(envelope.Message)
		if envelope.RequestID != "" {
			apiError.RequestID = envelope.RequestID
		}
	}
	return apiError
}

// IsUnauthenticated reports the terminal login failure used to stop polling.
func IsUnauthenticated(err error) bool {
	var apiError *APIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusUnauthorized
}
