// Package account owns the optional AnyTTY Cloud account session used by the
// shared Go client, CLI, TUI, and future desktop surfaces.
//
// Account login is never a startup requirement. The package only runs when a
// user explicitly invokes cloud login; all Local-First routes continue to work
// without a session.
package account

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anytty/anytty/access/localstate"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

// SessionSchemaVersion is the on-disk account session schema.
const SessionSchemaVersion = 1

var (
	// ErrSessionNotFound indicates that the user is not logged in.
	ErrSessionNotFound = errors.New("cloud account session was not found")
	// ErrSessionMalformed indicates that the account session file is invalid.
	ErrSessionMalformed = errors.New("cloud account session is malformed")
)

// Profile is the non-secret account projection stored next to the credential.
type Profile struct {
	AccountID   string   `json:"account_id"`
	Email       string   `json:"email,omitempty"`
	DisplayName string   `json:"display_name,omitempty"`
	Roles       []string `json:"roles,omitempty"`
}

// Session is the optional Cloud control-plane login. RefreshToken is the only
// durable credential; access tokens are short-lived and can always be renewed.
type Session struct {
	SchemaVersion    int       `json:"schema_version"`
	ControllerOrigin string    `json:"controller_origin"`
	Profile          Profile   `json:"profile"`
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshID        string    `json:"refresh_id"`
	RefreshToken     []byte    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// DefaultSessionPath returns the owner-only path shared by CLI and TUI.
func DefaultSessionPath() string {
	return filepath.Join(localstate.RemoteRootDir(), "cloud_account.json")
}

// SessionFromLogin projects a successful login response into a stored session.
func SessionFromLogin(origin string, response *cloudv1.LoginAccountResponse, now time.Time) (Session, error) {
	if response == nil || response.GetAccount() == nil || response.GetCredential() == nil {
		return Session{}, ErrSessionMalformed
	}
	session, err := sessionFromProto(origin, response.GetAccount(), response.GetRoles(), response.GetCredential(), now)
	if err != nil {
		return Session{}, err
	}
	return session, nil
}

// SessionFromRefresh projects a token refresh response into a stored session.
func SessionFromRefresh(origin string, response *cloudv1.RefreshAccountTokenResponse, now time.Time) (Session, error) {
	if response == nil {
		return Session{}, ErrSessionMalformed
	}
	return sessionFromProto(origin, response.GetAccount(), response.GetRoles(), response.GetCredential(), now)
}

// SessionFromDevicePoll projects an approved Device Code poll into a stored session.
func SessionFromDevicePoll(origin string, response *cloudv1.PollDeviceLoginResponse, now time.Time) (Session, error) {
	if response == nil {
		return Session{}, ErrSessionMalformed
	}
	return sessionFromProto(origin, response.GetAccount(), response.GetRoles(), response.GetCredential(), now)
}

// ApplyLogin replaces the account and rotated credential after a refresh.
func (session Session) ApplyLogin(origin string, response *cloudv1.LoginAccountResponse, now time.Time) (Session, error) {
	next, err := SessionFromLogin(origin, response, now)
	if err != nil {
		return Session{}, err
	}
	return next, nil
}

func sessionFromProto(origin string, profile *cloudv1.AccountProfile, roles []cloudv1.AccountRole, credential *cloudv1.AccountTokenCredential, now time.Time) (Session, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" || profile.GetAccountId() == "" || credential.GetAccessToken() == "" || len(credential.GetRefreshToken()) == 0 || credential.GetAccessExpiresAt() == nil || credential.GetRefreshExpiresAt() == nil {
		return Session{}, ErrSessionMalformed
	}
	now = now.UTC()
	session := Session{
		SchemaVersion: SessionSchemaVersion, ControllerOrigin: origin,
		Profile:     Profile{AccountID: profile.GetAccountId(), Email: profile.GetEmail(), DisplayName: profile.GetDisplayName()},
		AccessToken: credential.GetAccessToken(), AccessExpiresAt: credential.GetAccessExpiresAt().AsTime().UTC(),
		RefreshID: credential.GetRefreshId(), RefreshToken: append([]byte(nil), credential.GetRefreshToken()...),
		RefreshExpiresAt: credential.GetRefreshExpiresAt().AsTime().UTC(), UpdatedAt: now,
	}
	for _, role := range roles {
		session.Profile.Roles = append(session.Profile.Roles, role.String())
	}
	if err := session.Validate(); err != nil {
		return Session{}, err
	}
	return session, nil
}

// Validate checks the session invariant needed before persisting or using it.
func (session Session) Validate() error {
	if session.SchemaVersion != SessionSchemaVersion || strings.TrimSpace(session.ControllerOrigin) == "" ||
		session.Profile.AccountID == "" || session.AccessToken == "" || len(session.RefreshToken) == 0 ||
		session.AccessExpiresAt.IsZero() || session.RefreshExpiresAt.IsZero() || session.UpdatedAt.IsZero() {
		return ErrSessionMalformed
	}
	if !session.RefreshExpiresAt.After(session.AccessExpiresAt) {
		return ErrSessionMalformed
	}
	return nil
}

// AccessExpired reports whether the access token needs refresh before use.
func (session Session) AccessExpired(now time.Time) bool {
	return !now.Add(time.Minute).Before(session.AccessExpiresAt)
}

// Expired reports whether the durable refresh token can no longer be used.
func (session Session) Expired(now time.Time) bool {
	return !now.Before(session.RefreshExpiresAt)
}

// LoadSession reads an owner-only account session. Missing files are reported
// as ErrSessionNotFound so callers can silently keep Local-First behavior.
func LoadSession(path string) (Session, error) {
	payload, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return Session{}, ErrSessionNotFound
	}
	if err != nil {
		return Session{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var session Session
	if err := decoder.Decode(&session); err != nil {
		return Session{}, fmt.Errorf("%w: %v", ErrSessionMalformed, err)
	}
	if err := decoder.Decode(&struct{}{}); err == nil {
		return Session{}, fmt.Errorf("%w: trailing data", ErrSessionMalformed)
	}
	if err := session.Validate(); err != nil {
		return Session{}, err
	}
	return session, nil
}

// SaveSession atomically writes the account session with owner-only mode.
func SaveSession(path string, session Session) error {
	if err := session.Validate(); err != nil {
		return err
	}
	path = filepath.Clean(path)
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	temp, err := os.CreateTemp(directory, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(payload); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// DeleteSession removes the local session; a missing file is success.
func DeleteSession(path string) error {
	err := os.Remove(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
