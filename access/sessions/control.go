package sessions

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

const (
	// revokedRetention keeps revoked persistent grants fenced long enough to
	// cover a session that finished authentication just before the revoke
	// commit raced with Track.
	revokedRetention = 10 * time.Minute
	// ephemeralRevokedRetention bounds one-shot assist grants. They never need
	// the full persistent retention window.
	ephemeralRevokedRetention = time.Minute
)

// CloseReason is the stable reason carried by TypeSessionClose / CloseWithReason.
// It aliases transport.CloseReason so the session control plane and the
// transport contract share one enum truth; String and Terminal live in
// shared/transport.
type CloseReason = transport.CloseReason

const (
	// CloseReasonUnspecified is the zero value while a session is open or when a
	// peer vanished without a reason. It is not a terminal reason.
	CloseReasonUnspecified CloseReason = transport.CloseReasonUnspecified
	CloseReasonNormal      CloseReason = transport.CloseReasonNormal
	CloseReasonAuthRevoked CloseReason = transport.CloseReasonAuthRevoked
	CloseReasonAuthExpired CloseReason = transport.CloseReasonAuthExpired
	// CloseReasonEphemeralEnded ends a one-shot assistance session.
	CloseReasonEphemeralEnded CloseReason = transport.CloseReasonEphemeralEnded
	CloseReasonHostDenied     CloseReason = transport.CloseReasonHostDenied
)

// RemoteSessionInfo is the authenticated session projection held by the access server.
type RemoteSessionInfo struct {
	SessionID   string
	GrantID     string
	PrincipalID string
	ClientLabel string
	AccessLabel string
	Level       remoteauth.AccessLevel
	Mode        remoteauth.GrantMode
	Origin      remoteauth.GrantOrigin
	Manage      bool
	ConnectedAt time.Time
	ExpiresAt   time.Time
}

// SessionControl is the per-session control handle used by the active-session registry.
type SessionControl interface {
	Info() RemoteSessionInfo
	EffectiveLevel() remoteauth.AccessLevel
	SetViewOnly(viewOnly bool) error
	CloseWithReason(reason CloseReason) error
}

// DesktopActivity is an optional extension implemented by SessionControl
// handles that own a desktop capture. It is read when active-session views are
// projected and when the registry emits an update.
type DesktopActivity interface {
	DesktopActive() bool
}

// SessionActivityListener is an optional extension used by SessionControl
// handles that change their projection outside registry calls (for example
// desktop capture open/close). The listener must only be invoked after the
// change, without holding locks that the registry projection needs.
type SessionActivityListener interface {
	SetActivityListener(func())
}

// ActiveSessionView is the redacted active-session projection exposed to CLI/UI.
type ActiveSessionView struct {
	SessionID     string
	GrantID       string
	ClientLabel   string
	AccessLabel   string
	Level         remoteauth.AccessLevel
	Mode          remoteauth.GrantMode
	Origin        remoteauth.GrantOrigin
	ConnectedAt   time.Time
	ExpiresAt     time.Time
	DesktopActive bool
}

// ActiveSessionEvent is emitted when a session connects, updates, or disconnects.
type ActiveSessionEvent struct {
	Kind    string
	Session ActiveSessionView
}

type sessionEntry struct {
	control        SessionControl
	onEphemeralEnd func(string)
	connectedAt    time.Time
	timer          *time.Timer
	once           sync.Once
}

type revokedGrant struct {
	at        time.Time
	ephemeral bool
}

// Registry tracks authenticated sessions independently of the transport implementation.
type Registry struct {
	mu        sync.Mutex
	bySession map[string]*sessionEntry
	byGrant   map[string]map[*sessionEntry]struct{}
	bySubject map[string]map[*sessionEntry]struct{}
	revoked   map[string]revokedGrant
	watchers  map[chan ActiveSessionEvent]struct{}
}

// NewRegistry creates an empty active-session registry.
func NewRegistry() *Registry {
	return &Registry{
		bySession: make(map[string]*sessionEntry),
		byGrant:   make(map[string]map[*sessionEntry]struct{}),
		bySubject: make(map[string]map[*sessionEntry]struct{}),
		revoked:   make(map[string]revokedGrant),
		watchers:  make(map[chan ActiveSessionEvent]struct{}),
	}
}

// Track registers one session and returns an idempotent release function.
// Ephemeral grants are ended exactly once when the session exits or the registry closes it.
func (registry *Registry) Track(control SessionControl, onEphemeralEnd func(grantID string)) func() {
	if registry == nil || control == nil {
		return func() {}
	}
	info := control.Info()
	info.SessionID = strings.TrimSpace(info.SessionID)
	now := time.Now().UTC()
	if info.ConnectedAt.IsZero() {
		info.ConnectedAt = now
	}
	if info.SessionID == "" {
		return func() {}
	}
	entry := &sessionEntry{control: control, onEphemeralEnd: onEphemeralEnd, connectedAt: info.ConnectedAt}
	registry.mu.Lock()
	registry.pruneRevokedLocked(now)
	if registry.isRevokedLocked(info.GrantID, now) {
		registry.mu.Unlock()
		_ = control.CloseWithReason(CloseReasonAuthRevoked)
		return func() {}
	}
	// Replace a duplicate session ID without leaking the old entry.
	if previous := registry.bySession[info.SessionID]; previous != nil {
		registry.detachLocked(info.SessionID, previous)
	}
	registry.bySession[info.SessionID] = entry
	if info.GrantID != "" {
		group := registry.byGrant[info.GrantID]
		if group == nil {
			group = make(map[*sessionEntry]struct{})
			registry.byGrant[info.GrantID] = group
		}
		group[entry] = struct{}{}
	}
	if info.PrincipalID != "" {
		group := registry.bySubject[info.PrincipalID]
		if group == nil {
			group = make(map[*sessionEntry]struct{})
			registry.bySubject[info.PrincipalID] = group
		}
		group[entry] = struct{}{}
	}
	if !info.ExpiresAt.IsZero() {
		delay := time.Until(info.ExpiresAt)
		if delay < 0 {
			delay = 0
		}
		entry.timer = time.AfterFunc(delay, func() { registry.expire(info.SessionID, entry) })
	}
	if listener, ok := control.(SessionActivityListener); ok {
		listener.SetActivityListener(func() { registry.notifyActivity(info.SessionID, entry) })
	}
	registry.notifyLocked("connected", control, info, control.EffectiveLevel())
	registry.mu.Unlock()
	return func() { registry.release(info.SessionID, entry, CloseReasonNormal) }
}

// ListActive returns a stable, sorted projection of currently active sessions.
func (registry *Registry) ListActive() []ActiveSessionView {
	if registry == nil {
		return nil
	}
	registry.mu.Lock()
	views := make([]ActiveSessionView, 0, len(registry.bySession))
	for _, entry := range registry.bySession {
		views = append(views, sessionViewAt(entry.control, entry.connectedAt))
	}
	registry.mu.Unlock()
	sort.Slice(views, func(i, j int) bool { return views[i].SessionID < views[j].SessionID })
	return views
}

// SetViewOnly applies dynamic downgrade/upgrade to one live session.
func (registry *Registry) SetViewOnly(sessionID string, viewOnly bool) (ActiveSessionView, error) {
	if registry == nil {
		return ActiveSessionView{}, ErrSessionNotFound
	}
	registry.mu.Lock()
	entry := registry.bySession[strings.TrimSpace(sessionID)]
	registry.mu.Unlock()
	if entry == nil {
		return ActiveSessionView{}, ErrSessionNotFound
	}
	if err := entry.control.SetViewOnly(viewOnly); err != nil {
		return ActiveSessionView{}, err
	}
	view := sessionViewAt(entry.control, entry.connectedAt)
	registry.notify("updated", view)
	return view, nil
}

// KickSession closes one session with a terminal reason.
func (registry *Registry) KickSession(sessionID string, reason CloseReason) (string, bool) {
	if registry == nil {
		return "", false
	}
	registry.mu.Lock()
	entry := registry.bySession[strings.TrimSpace(sessionID)]
	registry.mu.Unlock()
	if entry == nil {
		return "", false
	}
	info := entry.control.Info()
	registry.release(info.SessionID, entry, reason)
	return info.GrantID, true
}

// CloseGrantWithReason revokes one grant and closes all of its active sessions.
func (registry *Registry) CloseGrantWithReason(grantID string, reason CloseReason) int {
	if registry == nil {
		return 0
	}
	grantID = strings.TrimSpace(grantID)
	if grantID == "" {
		return 0
	}
	now := time.Now().UTC()
	registry.mu.Lock()
	registry.pruneRevokedLocked(now)
	entries := make([]*sessionEntry, 0, len(registry.byGrant[grantID]))
	ephemeral := true
	for entry := range registry.byGrant[grantID] {
		entries = append(entries, entry)
		if entry.control.Info().Mode != remoteauth.GrantModeEphemeral {
			ephemeral = false
		}
	}
	if len(entries) == 0 {
		ephemeral = false
	}
	registry.revoked[grantID] = revokedGrant{at: now, ephemeral: ephemeral}
	registry.mu.Unlock()
	for _, entry := range entries {
		registry.release(entry.control.Info().SessionID, entry, reason)
	}
	return len(entries)
}

// CloseSubjectWithReason closes all sessions bound to a client subject key.
func (registry *Registry) CloseSubjectWithReason(subject string, reason CloseReason) int {
	if registry == nil {
		return 0
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return 0
	}
	registry.mu.Lock()
	entries := make([]*sessionEntry, 0, len(registry.bySubject[subject]))
	for entry := range registry.bySubject[subject] {
		entries = append(entries, entry)
	}
	registry.mu.Unlock()
	for _, entry := range entries {
		registry.release(entry.control.Info().SessionID, entry, reason)
	}
	return len(entries)
}

// Subscribe returns a bounded event stream for desktop overlays and CLI watchers.
func (registry *Registry) Subscribe() (<-chan ActiveSessionEvent, func()) {
	if registry == nil {
		ch := make(chan ActiveSessionEvent)
		close(ch)
		return ch, func() {}
	}
	ch := make(chan ActiveSessionEvent, 32)
	registry.mu.Lock()
	registry.watchers[ch] = struct{}{}
	registry.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			registry.mu.Lock()
			if _, exists := registry.watchers[ch]; exists {
				delete(registry.watchers, ch)
				close(ch)
			}
			registry.mu.Unlock()
		})
	}
}

// ActiveGrant reports the number of sessions for a grant.
func (registry *Registry) ActiveGrant(grantID string) int {
	if registry == nil {
		return 0
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return len(registry.byGrant[strings.TrimSpace(grantID)])
}

// CloseAll closes all sessions; ephemeral callbacks are still delivered.
func (registry *Registry) CloseAll() {
	if registry == nil {
		return
	}
	registry.mu.Lock()
	entries := make([]*sessionEntry, 0, len(registry.bySession))
	for _, entry := range registry.bySession {
		entries = append(entries, entry)
	}
	registry.mu.Unlock()
	for _, entry := range entries {
		registry.release(entry.control.Info().SessionID, entry, CloseReasonNormal)
	}
}

func (registry *Registry) expire(sessionID string, entry *sessionEntry) {
	registry.mu.Lock()
	current := registry.bySession[strings.TrimSpace(sessionID)] == entry
	registry.mu.Unlock()
	if current {
		registry.release(sessionID, entry, CloseReasonAuthExpired)
	}
}

func (registry *Registry) release(sessionID string, entry *sessionEntry, reason CloseReason) {
	if registry == nil || entry == nil {
		return
	}
	registry.mu.Lock()
	if registry.bySession[strings.TrimSpace(sessionID)] != entry {
		registry.mu.Unlock()
		return
	}
	info := entry.control.Info()
	registry.detachLocked(sessionID, entry)
	if entry.timer != nil {
		entry.timer.Stop()
	}
	now := time.Now().UTC()
	if info.Mode == remoteauth.GrantModeEphemeral && info.GrantID != "" {
		if revoked, ok := registry.revoked[info.GrantID]; ok {
			// The one-shot grant has no local session left; keep only the short
			// late-attach fence instead of the full persistent retention.
			revoked.at = now
			revoked.ephemeral = true
			registry.revoked[info.GrantID] = revoked
		}
	}
	registry.notifyLocked("disconnected", entry.control, info, entry.control.EffectiveLevel())
	registry.mu.Unlock()

	entry.once.Do(func() {
		_ = entry.control.CloseWithReason(reason)
		if info.Mode == remoteauth.GrantModeEphemeral && entry.onEphemeralEnd != nil {
			entry.onEphemeralEnd(info.GrantID)
		}
	})
}

func (registry *Registry) detachLocked(sessionID string, entry *sessionEntry) {
	delete(registry.bySession, strings.TrimSpace(sessionID))
	if listener, ok := entry.control.(SessionActivityListener); ok {
		listener.SetActivityListener(nil)
	}
	if group := registry.byGrant[entry.control.Info().GrantID]; group != nil {
		delete(group, entry)
		if len(group) == 0 {
			delete(registry.byGrant, entry.control.Info().GrantID)
		}
	}
	if group := registry.bySubject[entry.control.Info().PrincipalID]; group != nil {
		delete(group, entry)
		if len(group) == 0 {
			delete(registry.bySubject, entry.control.Info().PrincipalID)
		}
	}
}

func (registry *Registry) notify(kind string, view ActiveSessionView) {
	registry.mu.Lock()
	registry.notifyWatchersLocked(kind, view)
	registry.mu.Unlock()
}

func (registry *Registry) notifyLocked(kind string, control SessionControl, info RemoteSessionInfo, effective remoteauth.AccessLevel) {
	active := false
	if kind != "disconnected" {
		// A disconnected session no longer projects a live desktop even if its
		// capture cleanup runs asynchronously after the close.
		active = desktopActive(control)
	}
	view := ActiveSessionView{
		SessionID: info.SessionID, GrantID: info.GrantID, ClientLabel: info.ClientLabel, AccessLabel: info.AccessLabel,
		Level: effective, Mode: info.Mode, Origin: info.Origin, ConnectedAt: info.ConnectedAt, ExpiresAt: info.ExpiresAt,
		DesktopActive: active,
	}
	registry.notifyWatchersLocked(kind, view)
}

func (registry *Registry) notifyActivity(sessionID string, entry *sessionEntry) {
	registry.mu.Lock()
	if registry.bySession[strings.TrimSpace(sessionID)] != entry {
		registry.mu.Unlock()
		return
	}
	view := sessionViewAt(entry.control, entry.connectedAt)
	registry.notifyWatchersLocked("updated", view)
	registry.mu.Unlock()
}

func (registry *Registry) isRevokedLocked(grantID string, now time.Time) bool {
	if grantID == "" {
		return false
	}
	revoked, ok := registry.revoked[grantID]
	if !ok {
		return false
	}
	if revokedExpired(revoked, now) {
		delete(registry.revoked, grantID)
		return false
	}
	return true
}

func (registry *Registry) pruneRevokedLocked(now time.Time) {
	for grantID, revoked := range registry.revoked {
		if revokedExpired(revoked, now) {
			delete(registry.revoked, grantID)
		}
	}
}

func revokedExpired(revoked revokedGrant, now time.Time) bool {
	retention := revokedRetention
	if revoked.ephemeral {
		retention = ephemeralRevokedRetention
	}
	return !now.Before(revoked.at.Add(retention))
}

func desktopActive(control SessionControl) bool {
	activity, ok := control.(DesktopActivity)
	return ok && activity.DesktopActive()
}

func (registry *Registry) notifyWatchersLocked(kind string, view ActiveSessionView) {
	event := ActiveSessionEvent{Kind: kind, Session: view}
	for watcher := range registry.watchers {
		select {
		case watcher <- event:
		default:
		}
	}
}

func sessionViewAt(control SessionControl, connectedAt time.Time) ActiveSessionView {
	info := control.Info()
	return ActiveSessionView{
		SessionID: info.SessionID, GrantID: info.GrantID, ClientLabel: info.ClientLabel, AccessLabel: info.AccessLabel,
		Level: control.EffectiveLevel(), Mode: info.Mode, Origin: info.Origin, ConnectedAt: connectedAt, ExpiresAt: info.ExpiresAt,
		DesktopActive: desktopActive(control),
	}
}

// ErrSessionNotFound is returned by control operations on an unknown session.
var ErrSessionNotFound = errors.New("session not found")
