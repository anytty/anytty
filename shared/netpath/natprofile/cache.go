package natprofile

import (
	"context"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/netpath"
)

// DefaultCacheTTL is the default lifetime of a cached NAT profile for a given
// netpath.Path.Key().
const DefaultCacheTTL = 30 * time.Minute

type cacheEntry struct {
	profile   Profile
	expiresAt time.Time
}

type inflightCall struct {
	done    chan struct{}
	profile Profile
	err     error
}

// Cache caches NAT Profile results keyed by netpath.Path.Key() with a
// configurable TTL (default 30 minutes) and thread-safe singleflight
// deduplication for concurrent probes on the same network path.
type Cache struct {
	ttl     time.Duration
	nowFn   func() time.Time
	probeFn func(context.Context, ProbeConfig) (Profile, error)

	mu       sync.Mutex
	gen      uint64
	entries  map[string]cacheEntry
	inflight map[string]*inflightCall
}

// CacheOption configures a Cache.
type CacheOption func(*Cache)

// WithTTL overrides the cache TTL (defaults to DefaultCacheTTL = 30m).
func WithTTL(ttl time.Duration) CacheOption {
	return func(c *Cache) {
		if ttl > 0 {
			c.ttl = ttl
		}
	}
}

// WithNow overrides the clock used for TTL checks (primarily for tests).
func WithNow(now func() time.Time) CacheOption {
	return func(c *Cache) {
		if now != nil {
			c.nowFn = now
		}
	}
}

// WithProbeFunc overrides the underlying Probe function (primarily for tests).
func WithProbeFunc(fn func(context.Context, ProbeConfig) (Profile, error)) CacheOption {
	return func(c *Cache) {
		if fn != nil {
			c.probeFn = fn
		}
	}
}

// NewCache creates a thread-safe NAT profile cache with singleflight
// deduplication and a default 30-minute TTL.
func NewCache(opts ...CacheOption) *Cache {
	c := &Cache{
		ttl:      DefaultCacheTTL,
		nowFn:    time.Now,
		probeFn:  Probe,
		entries:  make(map[string]cacheEntry),
		inflight: make(map[string]*inflightCall),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Get returns a non-expired cached Profile for pathKey if present.
func (c *Cache) Get(pathKey string) (Profile, bool) {
	if c == nil {
		return Profile{}, false
	}
	now := c.nowFn()
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[pathKey]
	if !ok {
		return Profile{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(c.entries, pathKey)
		return Profile{}, false
	}
	return entry.profile, true
}

// Invalidate clears all cached entries and invalidates any in-flight probes so
// their results cannot repopulate stale entries.
func (c *Cache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.gen++
	clear(c.entries)
	clear(c.inflight)
	c.mu.Unlock()
}

// InvalidateKey removes a single pathKey from the cache and invalidates any
// in-flight probe for that key so its result cannot repopulate a stale entry.
func (c *Cache) InvalidateKey(pathKey string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.gen++
	delete(c.entries, pathKey)
	delete(c.inflight, pathKey)
	c.mu.Unlock()
}

// GetOrProbe returns a cached Profile for the active netpath.Path.Key(), or
// runs a single deduplicated Probe if absent or expired. Concurrent callers
// waiting on the same pathKey share one in-flight Probe while still honoring
// their individual ctx cancellation.
func (c *Cache) GetOrProbe(ctx context.Context, cfg ProbeConfig) (Profile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if c == nil {
		return Probe(ctx, cfg)
	}

	pathKey := resolvePathKey(cfg)
	now := c.nowFn()

	c.mu.Lock()
	if entry, ok := c.entries[pathKey]; ok {
		if now.Before(entry.expiresAt) {
			c.mu.Unlock()
			return entry.profile, nil
		}
		delete(c.entries, pathKey)
	}
	if call, ok := c.inflight[pathKey]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.profile, call.err
		case <-ctx.Done():
			return Profile{}, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		c.mu.Unlock()
		return Profile{}, err
	}

	startGen := c.gen
	call := &inflightCall{done: make(chan struct{})}
	c.inflight[pathKey] = call
	c.mu.Unlock()

	// Run the shared probe with a detached context bounded by a generous safety
	// timeout so one waiter canceling does not abort another concurrent waiter.
	probeTimeout := cfg.Timeout
	if probeTimeout <= 0 {
		probeTimeout = DefaultProbeTimeout
	}
	sharedTimeout := 4 * probeTimeout
	if sharedTimeout < 5*time.Second {
		sharedTimeout = 5 * time.Second
	}
	go func() {
		defer func() {
			c.mu.Lock()
			if c.inflight[pathKey] == call {
				delete(c.inflight, pathKey)
			}
			c.mu.Unlock()
			close(call.done)
		}()

		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sharedTimeout)
		defer cancel()

		localCfg := cfg
		if localCfg.Now == nil {
			localCfg.Now = c.nowFn
		}
		prof, err := c.probeFn(probeCtx, localCfg)
		if err == nil {
			if prof.PathKey == "" {
				prof.PathKey = pathKey
			}
			completedAt := c.nowFn()
			if prof.ProbedAt.IsZero() {
				prof.ProbedAt = completedAt
			}
			c.mu.Lock()
			if c.gen == startGen {
				c.entries[pathKey] = cacheEntry{
					profile:   prof,
					expiresAt: completedAt.Add(c.ttl),
				}
			}
			c.mu.Unlock()
		}
		call.profile = prof
		call.err = err
	}()

	select {
	case <-call.done:
		return call.profile, call.err
	case <-ctx.Done():
		return Profile{}, ctx.Err()
	}
}

func resolvePathKey(cfg ProbeConfig) string {
	if cfg.Path != nil {
		return cfg.Path.Key()
	}
	return ActivePathKey(netpath.Paths())
}
