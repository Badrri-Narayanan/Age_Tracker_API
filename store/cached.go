package store

import (
	"context"
	"sync"
	"time"

	"main/model"
)

// Cached serves reads from memory for up to ttl and drops a customer's entry whenever they write.
// It is only correct while this process is the database's sole writer: a second instance would not see the other's invalidations.
type Cached struct {
	next   Store
	people *ttlMap[[]model.People]
	users  *ttlMap[User]
	stop   chan struct{}
	once   sync.Once
}

func NewCached(next Store, ttl time.Duration) *Cached {
	return newCachedWithClock(next, ttl, time.Now)
}

func newCachedWithClock(next Store, ttl time.Duration, now func() time.Time) *Cached {
	c := &Cached{
		next:   next,
		people: newTTLMap[[]model.People](ttl, now),
		users:  newTTLMap[User](ttl, now),
		stop:   make(chan struct{}),
	}
	go c.sweep(ttl)
	return c
}

func (c *Cached) Close() {
	c.once.Do(func() { close(c.stop) })
}

func (c *Cached) sweep(ttl time.Duration) {
	ticker := time.NewTicker(ttl)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.people.removeExpired()
			c.users.removeExpired()
		case <-c.stop:
			return
		}
	}
}

func (c *Cached) ListPeople(ctx context.Context, can string) ([]model.People, error) {
	rows, generation, hit := c.people.get(can)
	if hit {
		return clonePeople(rows), nil
	}
	rows, err := c.next.ListPeople(ctx, can)
	if err != nil {
		return nil, err
	}
	c.people.putIfUnchanged(can, clonePeople(rows), generation)
	return rows, nil
}

func (c *Cached) AddPerson(ctx context.Context, can, name string, dateOfBirth time.Time) (int64, error) {
	// Invalidate even on error: a timeout can arrive after the row was committed.
	defer c.people.invalidate(can)
	return c.next.AddPerson(ctx, can, name, dateOfBirth)
}

// Only found users are cached, so a username that does not exist yet can be registered and used straight away.
func (c *Cached) GetUserByUsername(ctx context.Context, username string) (User, error) {
	user, generation, hit := c.users.get(username)
	if hit {
		return user, nil
	}
	user, err := c.next.GetUserByUsername(ctx, username)
	if err != nil {
		return User{}, err
	}
	c.users.putIfUnchanged(username, user, generation)
	return user, nil
}

func (c *Cached) CreateUser(ctx context.Context, can, username, passwordHash string) error {
	defer c.users.invalidate(username)
	return c.next.CreateUser(ctx, can, username, passwordHash)
}

// Handlers fill in Age on the rows they get, so callers and the cache must never share a slice.
// The copy is never nil, so an empty list still serialises as [] rather than null.
func clonePeople(rows []model.People) []model.People {
	clone := make([]model.People, len(rows))
	copy(clone, rows)
	return clone
}

type ttlEntry[V any] struct {
	value      V
	hasValue   bool
	generation uint64
	expiresAt  time.Time
}

// ttlMap guards against a read that started before a write storing what it read after the write's invalidation.
// Each invalidation stamps the key with a new generation from a counter that never repeats; a reader may only store
// its result if the key's generation is still the one it saw before querying.
type ttlMap[V any] struct {
	mu      sync.Mutex
	entries map[string]*ttlEntry[V]
	counter uint64
	ttl     time.Duration
	now     func() time.Time
}

func newTTLMap[V any](ttl time.Duration, now func() time.Time) *ttlMap[V] {
	return &ttlMap[V]{entries: map[string]*ttlEntry[V]{}, ttl: ttl, now: now}
}

func (m *ttlMap[V]) get(key string) (value V, generation uint64, hit bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok {
		return value, 0, false
	}
	if entry.hasValue && m.now().Before(entry.expiresAt) {
		return entry.value, entry.generation, true
	}
	return value, entry.generation, false
}

func (m *ttlMap[V]) putIfUnchanged(key string, value V, generation uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var current uint64
	if entry, ok := m.entries[key]; ok {
		current = entry.generation
	}
	if current != generation {
		return
	}
	m.entries[key] = &ttlEntry[V]{value: value, hasValue: true, generation: generation, expiresAt: m.now().Add(m.ttl)}
}

func (m *ttlMap[V]) invalidate(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counter++
	m.entries[key] = &ttlEntry[V]{generation: m.counter, expiresAt: m.now().Add(m.ttl)}
}

func (m *ttlMap[V]) removeExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for key, entry := range m.entries {
		if !now.Before(entry.expiresAt) {
			delete(m.entries, key)
		}
	}
}

func (m *ttlMap[V]) len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
