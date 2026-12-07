// Package assist owns temporary assistance-code issuance, host consent, and
// ephemeral grant lifecycle. It never owns transport or persistent grants.
package assist

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
)

const (
	defaultTTL     = 5 * time.Minute
	maxTTL         = 10 * time.Minute
	maxPending     = 32
	consentTimeout = 2 * time.Minute
	maxClientLabel = 128
)

var (
	// ErrCodeUnavailable indicates an unknown, expired, or consumed code.
	ErrCodeUnavailable = errors.New("assist code unavailable")
	// ErrConsentNotFound indicates an unknown consent request.
	ErrConsentNotFound = errors.New("assist consent request not found")
	// ErrConsentPending indicates a code already has a pending request.
	ErrConsentPending = errors.New("assist code already has a pending consent request")
	// ErrCodeClaimedDuringRegistration indicates a code was consumed or selected
	// for pending consent before its Cloud registration completed.
	ErrCodeClaimedDuringRegistration = errors.New("assist code was claimed before Cloud registration completed")
	// ErrCloudUnavailable means no Cloud Edge is available for optional assist
	// code publication. The local/LAN code remains valid.
	ErrCloudUnavailable = errors.New("Cloud assist registration is unavailable")
)

// CreateCodeOptions controls one issued assistance code.
type CreateCodeOptions struct {
	TTL      time.Duration
	MaxLevel remoteauth.AccessLevel
}

// IssuedAssistCode is the host-facing code projection.
type IssuedAssistCode struct {
	Code      string
	RawCode   string
	LANPin    string
	MaxLevel  remoteauth.AccessLevel
	ExpiresAt time.Time
	// CloudRegistered is true only when a connected Cloud Edge accepted the
	// code. False means the code is local/LAN-only, not that issuance failed.
	CloudRegistered bool
}

// PendingConsent is a redacted host-facing consent request.
type PendingConsent struct {
	RequestID             string
	AssistCode            string
	ClientLabel           string
	SubjectKeyFingerprint string
	RequestedLevel        remoteauth.AccessLevel
	ExpiresAt             time.Time
}

// ConsentDecision is the host's response to a pending request.
type ConsentDecision struct {
	Allow bool
	Level remoteauth.AccessLevel
}

// CloudAssistRegistrar optionally publishes codes through a Cloud Edge.
type CloudAssistRegistrar interface {
	RegisterAssistCode(ctx context.Context, code string, expiresAt time.Time) error
	CancelAssistCode(ctx context.Context, code string) error
}

// BrokerOptions inject deterministic time/randomness and optional Cloud registration.
type BrokerOptions struct {
	Now            func() time.Time
	Random         io.Reader
	Cloud          CloudAssistRegistrar
	ConsentTimeout time.Duration
}

type issuedCode struct {
	raw      string
	code     string
	lanPin   string
	maxLevel remoteauth.AccessLevel
	expires  time.Time
	pending  string
}

type pendingRequest struct {
	view     PendingConsent
	decision chan ConsentDecision
}

// Broker implements remoteauth.AssistAuthorizer and access/contract.AssistService.
type Broker struct {
	mu       sync.Mutex
	now      func() time.Time
	random   io.Reader
	cloud    CloudAssistRegistrar
	timeout  time.Duration
	codes    map[string]*issuedCode
	pending  map[string]*pendingRequest
	watchers map[chan PendingConsent]struct{}
}

// NewBroker creates an empty in-memory assistance broker.
func NewBroker(options BrokerOptions) *Broker {
	now := options.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	random := options.Random
	if random == nil {
		random = rand.Reader
	}
	timeout := options.ConsentTimeout
	if timeout <= 0 {
		timeout = consentTimeout
	}
	return &Broker{
		now: now, random: random, cloud: options.Cloud, timeout: timeout,
		codes: make(map[string]*issuedCode), pending: make(map[string]*pendingRequest), watchers: make(map[chan PendingConsent]struct{}),
	}
}

// CreateCode issues one bounded assistance code and optionally registers it with Cloud.
func (broker *Broker) CreateCode(ctx context.Context, options CreateCodeOptions) (IssuedAssistCode, error) {
	if broker == nil {
		return IssuedAssistCode{}, errors.New("assist broker is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ttl := options.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}
	if ttl > maxTTL {
		return IssuedAssistCode{}, fmt.Errorf("assist code TTL exceeds maximum")
	}
	maxLevel := options.MaxLevel
	if maxLevel == "" {
		maxLevel = remoteauth.AccessLevelFull
	}
	if maxLevel != remoteauth.AccessLevelFull && maxLevel != remoteauth.AccessLevelViewOnly {
		return IssuedAssistCode{}, fmt.Errorf("unsupported assist access level %q", maxLevel)
	}
	now := broker.now().UTC()
	broker.mu.Lock()
	broker.compactLocked(now)
	var raw string
	for attempts := 0; attempts < 16; attempts++ {
		generated, err := remoteauth.GenerateAssistCode(broker.random)
		if err != nil {
			broker.mu.Unlock()
			return IssuedAssistCode{}, err
		}
		if _, exists := broker.codes[generated]; !exists {
			raw = generated
			break
		}
	}
	if raw == "" {
		broker.mu.Unlock()
		return IssuedAssistCode{}, fmt.Errorf("assist code collision limit reached")
	}
	pin, err := remoteauth.GenerateAssistLANPin(broker.random)
	if err != nil {
		broker.mu.Unlock()
		return IssuedAssistCode{}, err
	}
	expires := now.Add(ttl)
	issued := &issuedCode{raw: raw, code: remoteauth.FormatAssistCode(raw), lanPin: pin, maxLevel: maxLevel, expires: expires}
	broker.codes[raw] = issued
	broker.mu.Unlock()

	// Cloud registration is a network call. It must never run under broker.mu:
	// CreateCode/Authorize/CancelCode/Decide stay available while it is slow.
	if broker.cloud != nil {
		if err := broker.cloud.RegisterAssistCode(ctx, raw, expires); err != nil {
			if errors.Is(err, ErrCloudUnavailable) {
				// Local-First: no Edge is connected (or Cloud is disabled), so
				// the code was never published. Keep it usable on LAN instead
				// of failing host assistance.
				broker.mu.Lock()
				current := broker.codes[raw]
				pending := current == issued && issued.pending != ""
				broker.mu.Unlock()
				if current != issued || pending {
					broker.rollbackCode(raw, issued)
					return IssuedAssistCode{}, fmt.Errorf("%w: code %s was claimed while Cloud was unavailable", ErrCodeClaimedDuringRegistration, issued.code)
				}
				return IssuedAssistCode{Code: issued.code, RawCode: raw, LANPin: pin, MaxLevel: maxLevel, ExpiresAt: expires}, nil
			}
			// Some registrars can commit and still return an error (for example a
			// response-read failure). Remove the Cloud entry only when the local
			// code is gone or we removed our own exact entry; never cancel a
			// newer replacement.
			removed := broker.rollbackCode(raw, issued)
			broker.mu.Lock()
			current := broker.codes[raw]
			broker.mu.Unlock()
			if removed || current == nil {
				broker.cancelCloudCode(ctx, raw)
			}
			return IssuedAssistCode{}, fmt.Errorf("register assist code: %w", err)
		}
		broker.mu.Lock()
		current := broker.codes[raw]
		pending := current == issued && issued.pending != ""
		broker.mu.Unlock()
		if current != issued || pending {
			// Do not leave a Cloud code that this broker no longer exposes as an
			// untouched, locally-owned code.
			broker.rollbackCode(raw, issued)
			if current == nil {
				broker.cancelCloudCode(ctx, raw)
				return IssuedAssistCode{}, fmt.Errorf("%w: code %s was consumed", ErrCodeClaimedDuringRegistration, issued.code)
			}
			if current == issued {
				broker.cancelCloudCode(ctx, raw)
				return IssuedAssistCode{}, fmt.Errorf("%w: code %s already has a pending consent request", ErrCodeClaimedDuringRegistration, issued.code)
			}
			// A newer code reused this raw value. It owns the Cloud registration
			// now; never cancel or delete the replacement.
			return IssuedAssistCode{}, fmt.Errorf("%w: code %s was replaced", ErrCodeClaimedDuringRegistration, issued.code)
		}
		return IssuedAssistCode{Code: issued.code, RawCode: raw, LANPin: pin, MaxLevel: maxLevel, ExpiresAt: expires, CloudRegistered: true}, nil
	}
	return IssuedAssistCode{Code: issued.code, RawCode: raw, LANPin: pin, MaxLevel: maxLevel, ExpiresAt: expires}, nil
}

// rollbackCode removes an exact in-flight code. A newer replacement with the
// same raw code is never removed, and any consent already waiting on the
// removed code is denied so it cannot complete after CreateCode failed.
func (broker *Broker) rollbackCode(raw string, issued *issuedCode) bool {
	broker.mu.Lock()
	if broker.codes[raw] != issued {
		broker.mu.Unlock()
		return false
	}
	delete(broker.codes, raw)
	broker.denyPendingLocked(issued.pending)
	issued.pending = ""
	broker.mu.Unlock()
	return true
}

func (broker *Broker) cancelCloudCode(ctx context.Context, raw string) {
	if broker.cloud == nil {
		return
	}
	// The caller's context may already be cancelled (the registration was
	// abandoned). Give the cleanup one bounded, detached attempt.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = broker.cloud.CancelAssistCode(cleanupCtx, raw)
}

func (broker *Broker) denyPendingLocked(requestID string) {
	if requestID == "" {
		return
	}
	pending := broker.pending[requestID]
	if pending == nil {
		return
	}
	delete(broker.pending, requestID)
	select {
	case pending.decision <- ConsentDecision{Allow: false}:
	default:
	}
}

// CancelCode removes a code and any pending consent.
func (broker *Broker) CancelCode(ctx context.Context, code string) error {
	if broker == nil {
		return nil
	}
	raw, err := remoteauth.NormalizeAssistCode(code)
	if err != nil {
		return err
	}
	broker.mu.Lock()
	issued := broker.codes[raw]
	delete(broker.codes, raw)
	if issued != nil {
		if pending := broker.pending[issued.pending]; pending != nil {
			delete(broker.pending, issued.pending)
			select {
			case pending.decision <- ConsentDecision{Allow: false}:
			default:
			}
		}
	}
	broker.mu.Unlock()
	if broker.cloud != nil {
		err := broker.cloud.CancelAssistCode(ctx, raw)
		if errors.Is(err, ErrCloudUnavailable) {
			// The local code is already gone. Cloud is disabled or offline, so
			// there is no Edge entry left to remove.
			return nil
		}
		return err
	}
	return nil
}

// Authorize implements remoteauth.AssistAuthorizer.
func (broker *Broker) Authorize(ctx context.Context, request remoteauth.AssistAuthorizeRequest, onPending func(requestID string, deadline time.Time) error) (remoteauth.AccessLevel, error) {
	if broker == nil {
		return "", remoteauth.ErrAssistCodeInvalid
	}
	raw, err := remoteauth.NormalizeAssistCode(request.AssistCode)
	if err != nil {
		return "", err
	}
	if len(request.ClientPublicKey) != ed25519.PublicKeySize || request.SubjectKeyFingerprint != remoteauth.Fingerprint(request.ClientPublicKey) {
		return "", remoteauth.ErrGrantSubjectMismatch
	}
	requested := request.RequestedLevel
	if requested == "" {
		requested = remoteauth.AccessLevelFull
	}
	now := broker.now().UTC()
	broker.mu.Lock()
	broker.compactLocked(now)
	issued := broker.codes[raw]
	if issued == nil || !now.Before(issued.expires) {
		broker.mu.Unlock()
		return "", remoteauth.ErrAssistCodeInvalid
	}
	if issued.pending != "" {
		broker.mu.Unlock()
		return "", ErrConsentPending
	}
	if requested == remoteauth.AccessLevelFull && issued.maxLevel == remoteauth.AccessLevelViewOnly {
		requested = remoteauth.AccessLevelViewOnly
	}
	if len(broker.pending) >= maxPending {
		broker.mu.Unlock()
		return "", fmt.Errorf("assist consent queue is full")
	}
	requestID, err := randomID(broker.random)
	if err != nil {
		broker.mu.Unlock()
		return "", err
	}
	deadline := now.Add(broker.timeout)
	if deadline.After(issued.expires) {
		deadline = issued.expires
	}
	label := strings.TrimSpace(request.ClientLabel)
	if label == "" {
		label = "Remote assistant"
	}
	if len(label) > maxClientLabel {
		label = label[:maxClientLabel]
	}
	pending := &pendingRequest{view: PendingConsent{
		RequestID: requestID, AssistCode: issued.code, ClientLabel: label,
		SubjectKeyFingerprint: request.SubjectKeyFingerprint, RequestedLevel: requested, ExpiresAt: deadline,
	}, decision: make(chan ConsentDecision, 1)}
	issued.pending = requestID
	broker.pending[requestID] = pending
	broker.notifyPendingLocked(pending.view)
	broker.mu.Unlock()

	if onPending != nil {
		if err := onPending(requestID, deadline); err != nil {
			broker.abandon(requestID)
			return "", err
		}
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		broker.abandon(requestID)
		return "", ctx.Err()
	case <-timer.C:
		broker.abandon(requestID)
		return "", remoteauth.ErrAssistConsentTimeout
	case decision := <-pending.decision:
		broker.mu.Lock()
		delete(broker.pending, requestID)
		if issued.pending == requestID {
			issued.pending = ""
		}
		broker.mu.Unlock()
		if !decision.Allow {
			return "", remoteauth.ErrAssistHostDenied
		}
		granted := decision.Level
		if granted == "" {
			granted = requested
		}
		if requested == remoteauth.AccessLevelViewOnly && granted == remoteauth.AccessLevelFull {
			granted = remoteauth.AccessLevelViewOnly
		}
		if granted != remoteauth.AccessLevelFull && granted != remoteauth.AccessLevelViewOnly {
			return "", remoteauth.ErrGrantPolicyInvalid
		}
		broker.mu.Lock()
		delete(broker.codes, raw)
		broker.mu.Unlock()
		return granted, nil
	}
}

// ListPending returns a snapshot of pending consent requests.
func (broker *Broker) ListPending() []PendingConsent {
	if broker == nil {
		return nil
	}
	now := broker.now().UTC()
	broker.mu.Lock()
	defer broker.mu.Unlock()
	broker.compactLocked(now)
	result := make([]PendingConsent, 0, len(broker.pending))
	for _, pending := range broker.pending {
		result = append(result, pending.view)
	}
	return result
}

// Decide resolves a pending consent request.
func (broker *Broker) Decide(ctx context.Context, requestID string, allow bool, grantedLevel remoteauth.AccessLevel) error {
	if broker == nil {
		return ErrConsentNotFound
	}
	requestID = strings.TrimSpace(requestID)
	broker.mu.Lock()
	pending := broker.pending[requestID]
	if pending == nil {
		broker.mu.Unlock()
		return ErrConsentNotFound
	}
	delete(broker.pending, requestID)
	for _, issued := range broker.codes {
		if issued.pending == requestID {
			issued.pending = ""
		}
	}
	broker.mu.Unlock()
	select {
	case pending.decision <- ConsentDecision{Allow: allow, Level: grantedLevel}:
	default:
		return ErrConsentNotFound
	}
	return nil
}

// SubscribePending returns a bounded pending-consent stream for the host UI.
func (broker *Broker) SubscribePending() (<-chan PendingConsent, func()) {
	ch := make(chan PendingConsent, 32)
	broker.mu.Lock()
	broker.watchers[ch] = struct{}{}
	broker.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			broker.mu.Lock()
			if _, exists := broker.watchers[ch]; exists {
				delete(broker.watchers, ch)
				close(ch)
			}
			broker.mu.Unlock()
		})
	}
}

func (broker *Broker) abandon(requestID string) {
	broker.mu.Lock()
	delete(broker.pending, requestID)
	for _, issued := range broker.codes {
		if issued.pending == requestID {
			issued.pending = ""
		}
	}
	broker.mu.Unlock()
}

func (broker *Broker) compactLocked(now time.Time) {
	for raw, issued := range broker.codes {
		if !now.Before(issued.expires) {
			if issued.pending != "" {
				if pending := broker.pending[issued.pending]; pending != nil {
					delete(broker.pending, issued.pending)
					select {
					case pending.decision <- ConsentDecision{Allow: false}:
					default:
					}
				}
			}
			delete(broker.codes, raw)
		}
	}
}

func (broker *Broker) notifyPendingLocked(request PendingConsent) {
	for watcher := range broker.watchers {
		select {
		case watcher <- request:
		default:
		}
	}
}

func randomID(reader io.Reader) (string, error) {
	raw := make([]byte, 18)
	if _, err := io.ReadFull(reader, raw); err != nil {
		return "", err
	}
	return "assist-" + base64.RawURLEncoding.EncodeToString(raw), nil
}
