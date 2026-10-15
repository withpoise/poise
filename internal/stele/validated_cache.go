package stele

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// compositionAttempts is how many times a composition that a change overtook
// is composed again before its result is returned without being kept.
const compositionAttempts = 3

// keptValues is how many composed values the cache keeps: the complete project
// snapshot and the reviews that were asked for, the oldest of which goes
// first. A renderer that asks for many selections cannot make the host grow
// without bound.
const keptValues = 64

// composeFunc composes one value from the files of a composition.
type composeFunc func(files repoFiles) (any, error)

// validatedCache keeps what a host composed, with what each composition read.
// A kept value is answered only after the project is compared with its read
// set, so it is never older than the project, with or without a watcher.
// Requests that need the same value join one composition, unless a change
// happened after it started reading.
//
// @implements req.workspaceperformance.ab2124d8ed58 Answer an unchanged project from the kept result
type validatedCache struct {
	base  repoFiles
	store *contentStore
	// now is the clock the stamps of a composition are taken by.
	now func() time.Time
	// host is the context of the host: it stops compositions that nobody
	// waits for, and a request's own context only stops that request's wait.
	host context.Context

	mutex   sync.Mutex
	entries map[string]*cacheEntry
	// order lists the keys of the entries, oldest first.
	order   []string
	flights map[string]*flight
	// compositions counts the compositions started, and joined the requests
	// that waited for one, for the tests.
	compositions atomic.Int64
	joined       atomic.Int64
}

// cacheEntry is a kept value and the read set of the composition that made it.
type cacheEntry struct {
	value any
	set   *readSet
}

// flight is one composition in progress that requests wait for.
type flight struct {
	done  chan struct{}
	value any
	err   error
	// set is the read set of the attempt now running.
	set atomic.Pointer[readSet]
}

func newValidatedCache(base repoFiles, limit int) *validatedCache {
	return &validatedCache{
		base: base, store: newContentStore(limit), now: time.Now, host: context.Background(),
		entries: map[string]*cacheEntry{}, flights: map[string]*flight{},
	}
}

// bind makes the context of the host the one that stops compositions.
func (cache *validatedCache) bind(host context.Context) {
	cache.host = host
}

// get answers a request from the kept value of key when the project still
// gives everything it was composed from, and from a composition that started
// after the last change otherwise.
func (cache *validatedCache) get(ctx context.Context, key string, compose composeFunc) (any, error) {
	if value, kept := cache.kept(key); kept {
		return value, nil
	}
	running := cache.join(key, compose)
	cache.joined.Add(1)
	select {
	case <-running.done:
		return running.value, running.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// kept returns the value of key when it is current. Every request compares
// the project with the read set, whether or not anything told the host that a
// file changed.
//
// @implements req.workspaceperformance.03838d3ef6ca Stay correct without file notifications
func (cache *validatedCache) kept(key string) (any, bool) {
	cache.mutex.Lock()
	entry := cache.entries[key]
	cache.mutex.Unlock()
	if entry == nil {
		return nil, false
	}
	if entry.set.current() {
		return entry.value, true
	}
	cache.mutex.Lock()
	if cache.entries[key] == entry {
		cache.forget(key)
	}
	cache.mutex.Unlock()
	return nil, false
}

// observe reports whether the kept value of key is accepted by matches and
// the project still gives everything it was composed from. It never starts,
// joins or waits for a composition and keeps nothing: a missing or running
// value, a refused value, and an entry replaced or dropped while the project
// was compared are all answered false. A stale entry is forgotten as kept
// forgets it.
//
// @implements req.workspacefreshness.52e3b5b23f36 Keep freshness checks read-only and bounded
func (cache *validatedCache) observe(key string, matches func(value any) bool) bool {
	cache.mutex.Lock()
	entry := cache.entries[key]
	cache.mutex.Unlock()
	if entry == nil || !matches(entry.value) {
		return false
	}
	current := entry.set.current()
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if cache.entries[key] != entry {
		return false
	}
	if !current {
		cache.forget(key)
	}
	return current
}

// join finds the composition of key that a request that starts now may wait
// for, or starts one. A composition may be joined only while everything it
// has read still holds: it then reads the rest at or after this moment.
//
// @implements req.workspaceperformance.a1682e636779 Join concurrent requests for the same state
func (cache *validatedCache) join(key string, compose composeFunc) *flight {
	for {
		cache.mutex.Lock()
		running := cache.flights[key]
		cache.mutex.Unlock()
		if running != nil && running.set.Load().current() {
			return running
		}
		if started := cache.replace(key, running, compose); started != nil {
			return started
		}
	}
}

// replace starts a composition of key in place of the one a request found
// out of date, or none at all. It starts nothing when another request has
// replaced that composition in the meantime, and returns nil.
func (cache *validatedCache) replace(key string, outdated *flight, compose composeFunc) *flight {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if cache.flights[key] != outdated {
		return nil
	}
	started := &flight{done: make(chan struct{})}
	started.set.Store(newReadSet())
	cache.flights[key] = started
	go cache.compose(key, started, compose)
	return started
}

// compose runs a composition for the requests waiting on it. It runs under
// the host's context, so one request that gives up does not stop it.
func (cache *validatedCache) compose(key string, running *flight, compose composeFunc) {
	var set *readSet
	current := false
	for attempt := 0; attempt < compositionAttempts && !current; attempt++ {
		tracked := newTrackedFiles(cache.base, cache.store, newReadSet())
		tracked.now = cache.now
		set = tracked.set
		running.set.Store(set)
		cache.compositions.Add(1)
		running.value, running.err = compose(tracked)
		if running.err != nil || cache.host.Err() != nil {
			break
		}
		// A change during the composition may leave a mix of old and new
		// state, so the composition is repeated, and what a project that
		// never stands still gives is not kept.
		current = set.current()
	}
	cache.mutex.Lock()
	if running.err == nil && current {
		cache.keep(key, &cacheEntry{value: running.value, set: set})
	}
	if cache.flights[key] == running {
		delete(cache.flights, key)
	}
	cache.mutex.Unlock()
	close(running.done)
}

// keep stores an entry, dropping the oldest entries beyond the limit. The
// caller holds the mutex.
func (cache *validatedCache) keep(key string, entry *cacheEntry) {
	cache.forget(key)
	cache.entries[key] = entry
	cache.order = append(cache.order, key)
	for len(cache.order) > keptValues {
		cache.forget(cache.order[0])
	}
}

// forget drops one entry. The caller holds the mutex.
func (cache *validatedCache) forget(key string) {
	delete(cache.entries, key)
	if position := slices.Index(cache.order, key); position >= 0 {
		cache.order = slices.Delete(cache.order, position, position+1)
	}
}

// drop forgets every kept value, as after a write the host made. It is never
// needed for correctness: the next request would find the values stale.
func (cache *validatedCache) drop() {
	cache.mutex.Lock()
	clear(cache.entries)
	cache.order = nil
	cache.mutex.Unlock()
}
