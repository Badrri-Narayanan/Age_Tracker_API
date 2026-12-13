package store

import (
	"context"
	"errors"
	"time"

	"main/model"

	"github.com/maypok86/otter/v2"
)

// Enough for every active customer at this app's scale; past it, otter evicts the entries least likely to be read again.
const maxCachedEntries = 10_000

// Cached serves reads from memory for up to ttl and drops a customer's entry whenever they write.
// It is only correct while this process is the database's sole writer: a second instance would not see the other's invalidations.
type Cached struct {
	next   Store
	people *otter.Cache[string, []model.People]
	users  *otter.Cache[string, User]
}

func NewCached(next Store, ttl time.Duration) *Cached {
	return newCachedWithClock(next, ttl, nil)
}

func newCachedWithClock(next Store, ttl time.Duration, clock otter.Clock) *Cached {
	return &Cached{
		next: next,
		people: otter.Must(&otter.Options[string, []model.People]{
			MaximumSize:      maxCachedEntries,
			ExpiryCalculator: otter.ExpiryWriting[string, []model.People](ttl),
			Clock:            clock,
		}),
		users: otter.Must(&otter.Options[string, User]{
			MaximumSize:      maxCachedEntries,
			ExpiryCalculator: otter.ExpiryWriting[string, User](ttl),
			Clock:            clock,
		}),
	}
}

func (c *Cached) Close() {
	c.people.StopAllGoroutines()
	c.users.StopAllGoroutines()
}

// otter discards a loaded value if the key is invalidated while it loads, so a read racing a write never caches stale rows.
func (c *Cached) ListPeople(ctx context.Context, can string) ([]model.People, error) {
	rows, err := c.people.Get(ctx, can, otter.LoaderFunc[string, []model.People](func(ctx context.Context, can string) ([]model.People, error) {
		return c.next.ListPeople(ctx, can)
	}))
	if err != nil {
		return nil, err
	}
	return clonePeople(rows), nil
}

func (c *Cached) AddPerson(ctx context.Context, can, name string, dateOfBirth time.Time) (int64, error) {
	// Invalidate even on error: a timeout can arrive after the row was committed.
	defer c.people.Invalidate(can)
	return c.next.AddPerson(ctx, can, name, dateOfBirth)
}

// Missing users are reported to otter as otter.ErrNotFound, which it does not cache, so a new registration can log in straight away.
func (c *Cached) GetUserByUsername(ctx context.Context, username string) (User, error) {
	user, err := c.users.Get(ctx, username, otter.LoaderFunc[string, User](func(ctx context.Context, username string) (User, error) {
		user, err := c.next.GetUserByUsername(ctx, username)
		if errors.Is(err, ErrNotFound) {
			return User{}, otter.ErrNotFound
		}
		return user, err
	}))
	if errors.Is(err, otter.ErrNotFound) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (c *Cached) CreateUser(ctx context.Context, can, username, passwordHash string) error {
	defer c.users.Invalidate(username)
	return c.next.CreateUser(ctx, can, username, passwordHash)
}

// Handlers fill in Age on the rows they get, so callers and the cache must never share a slice.
// The copy is never nil, so an empty list still serialises as [] rather than null.
func clonePeople(rows []model.People) []model.People {
	clone := make([]model.People, len(rows))
	copy(clone, rows)
	return clone
}
