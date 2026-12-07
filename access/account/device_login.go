package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

var (
	// ErrDeviceLoginDenied means the browser account owner rejected the request.
	ErrDeviceLoginDenied = errors.New("cloud account login was denied")
	// ErrDeviceLoginExpired means the Device Code expired before approval.
	ErrDeviceLoginExpired = errors.New("cloud account login code expired")
)

// DeviceLoginPrompt is everything the terminal needs to show the user.
type DeviceLoginPrompt struct {
	UserCode        string
	VerificationURI string
	ExpiresAt       time.Time
	Interval        time.Duration
}

// DeviceLoginOptions configures one explicit browser-approved login.
type DeviceLoginOptions struct {
	ControllerOrigin string
	DeviceName       string
	ClientVersion    string
	HTTPClient       *http.Client
	OnPrompt         func(DeviceLoginPrompt) error
	// PollInterval overrides the Controller interval. Tests use short values;
	// production must honor the Controller's returned interval.
	PollInterval time.Duration
	Now          func() time.Time
}

// LoginDevice performs the Device Code flow and returns a session only after
// the account owner explicitly approves the code in an authenticated browser.
// No password or account token is ever entered in the terminal.
func LoginDevice(ctx context.Context, options DeviceLoginOptions) (Session, error) {
	client, err := NewClientWithHTTP(options.ControllerOrigin, options.HTTPClient)
	if err != nil {
		return Session{}, err
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	deviceName := strings.TrimSpace(options.DeviceName)
	if deviceName == "" {
		deviceName = "AnyTTY CLI"
	}
	begin, err := client.BeginDeviceLogin(ctx, &cloudv1.BeginDeviceLoginRequest{
		DeviceName: deviceName, ClientVersion: strings.TrimSpace(options.ClientVersion),
	})
	if err != nil {
		return Session{}, err
	}
	interval := time.Duration(begin.GetIntervalSeconds()) * time.Second
	if options.PollInterval > 0 {
		interval = options.PollInterval
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	expiresAt := time.Time{}
	if begin.GetExpiresAt() != nil {
		expiresAt = begin.GetExpiresAt().AsTime().UTC()
	}
	prompt := DeviceLoginPrompt{
		UserCode: begin.GetUserCode(), VerificationURI: begin.GetVerificationUri(),
		ExpiresAt: expiresAt, Interval: interval,
	}
	if options.OnPrompt != nil {
		if err := options.OnPrompt(prompt); err != nil {
			return Session{}, err
		}
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return Session{}, ctx.Err()
		case <-timer.C:
		}
		response, err := client.PollDeviceLogin(ctx, begin.GetDeviceCode())
		if err != nil {
			return Session{}, err
		}
		nextInterval := durationFromSeconds(response.GetIntervalSeconds(), interval)
		switch response.GetStatus() {
		case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_PENDING:
			timer.Reset(interval)
		case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_SLOW_DOWN:
			interval = nextInterval
			timer.Reset(interval)
		case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_APPROVED:
			session, err := SessionFromDevicePoll(options.ControllerOrigin, response, now())
			if err != nil {
				return Session{}, err
			}
			return session, nil
		case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_DENIED:
			return Session{}, ErrDeviceLoginDenied
		case cloudv1.DeviceLoginStatus_DEVICE_LOGIN_STATUS_EXPIRED:
			return Session{}, ErrDeviceLoginExpired
		default:
			return Session{}, fmt.Errorf("cloud Controller returned an unknown Device Code status %q", response.GetStatus().String())
		}
	}
}

func durationFromSeconds(seconds int64, fallback time.Duration) time.Duration {
	if seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

// RefreshSession rotates an expiring local session and returns the new value.
func RefreshSession(ctx context.Context, client *Client, session Session, now time.Time) (Session, error) {
	if client == nil {
		return Session{}, fmt.Errorf("cloud account client is unavailable")
	}
	response, err := client.Refresh(ctx, session.RefreshToken)
	if err != nil {
		return Session{}, err
	}
	return SessionFromRefresh(session.ControllerOrigin, response, now)
}
