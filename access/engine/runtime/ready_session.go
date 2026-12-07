package runtime

// readySessionUnwrapper is an optional internal projection used by composition
// roots (for example enginehost) that need to inspect adapter-specific optional
// capabilities on the terminal ReadyPeerSession. It deliberately returns only
// the transport-neutral runtime interface; no transport type enters runtime.
type readySessionUnwrapper interface {
	UnwrapReadySession() ApplicationReadyPeerSession
}

// UnwrapReadySession returns the innermost terminal ApplicationReadyPeerSession
// behind owner/shared leases. It is a read-only composition projection: callers
// must keep using the outer session for generation fences, Close and lifecycle.
func UnwrapReadySession(session ApplicationReadyPeerSession) ApplicationReadyPeerSession {
	seen := 0
	for session != nil && seen < 8 {
		provider, ok := session.(readySessionUnwrapper)
		if !ok {
			return session
		}
		next := provider.UnwrapReadySession()
		if next == nil || next == session {
			return session
		}
		session = next
		seen++
	}
	return session
}

func (lease *sharedApplicationLease) UnwrapReadySession() ApplicationReadyPeerSession {
	if lease == nil {
		return nil
	}
	return lease.ready
}

func (session *ownedApplicationSession) UnwrapReadySession() ApplicationReadyPeerSession {
	if session == nil {
		return nil
	}
	return session.terminal
}
