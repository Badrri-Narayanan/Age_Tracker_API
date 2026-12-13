package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"main/model"
)

type countingStore struct {
	mu         sync.Mutex
	people     map[string][]model.People
	users      map[string]User
	listCalls  int
	userCalls  int
	addErr     error
	listErr    error
	beforeList func()
	nextID     int
}

func newCountingStore() *countingStore {
	return &countingStore{people: map[string][]model.People{}, users: map[string]User{}}
}

func (s *countingStore) ListPeople(_ context.Context, can string) ([]model.People, error) {
	s.mu.Lock()
	s.listCalls++
	if s.listErr != nil {
		s.mu.Unlock()
		return nil, s.listErr
	}
	rows := append([]model.People(nil), s.people[can]...)
	hook := s.beforeList
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	return rows, nil
}

func (s *countingStore) AddPerson(_ context.Context, can, name string, dob time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.addErr != nil {
		return 0, s.addErr
	}
	s.nextID++
	s.people[can] = append(s.people[can], model.People{Id: s.nextID, Name: name, DateOfBirth: dob})
	return int64(s.nextID), nil
}

func (s *countingStore) GetUserByUsername(_ context.Context, username string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userCalls++
	user, ok := s.users[username]
	if !ok {
		return User{}, ErrNotFound
	}
	return user, nil
}

func (s *countingStore) CreateUser(_ context.Context, can, username, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[username] = User{CAN: can, Username: username, PasswordHash: hash}
	return nil
}

func (s *countingStore) calls() (list, user int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listCalls, s.userCalls
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) NowNano() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now.UnixNano()
}

func (c *fakeClock) Tick(time.Duration) <-chan time.Time {
	return nil
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

const (
	alice = "1111111111"
	bob   = "2222222222"
	ttl   = 10 * time.Minute
)

var ctx = context.Background()

func newTestCache(t *testing.T) (*Cached, *countingStore, *fakeClock) {
	backend := newCountingStore()
	clock := &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	cache := newCachedWithClock(backend, ttl, clock)
	t.Cleanup(cache.Close)
	return cache, backend, clock
}

func mustList(t *testing.T, cache *Cached, can string) []model.People {
	t.Helper()
	rows, err := cache.ListPeople(ctx, can)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func mustAdd(t *testing.T, cache *Cached, can, name string) {
	t.Helper()
	if _, err := cache.AddPerson(ctx, can, name, time.Date(1990, 5, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
}

func TestRepeatedReadsHitTheCache(t *testing.T) {
	cache, backend, _ := newTestCache(t)
	mustAdd(t, cache, alice, "Mum")

	for i := 0; i < 3; i++ {
		if rows := mustList(t, cache, alice); len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
	}
	if list, _ := backend.calls(); list != 1 {
		t.Fatalf("database queried %d times, want 1", list)
	}
}

func TestEntryExpiresAfterTTL(t *testing.T) {
	cache, backend, clock := newTestCache(t)
	mustList(t, cache, alice)

	clock.advance(ttl - time.Second)
	mustList(t, cache, alice)
	if list, _ := backend.calls(); list != 1 {
		t.Fatalf("queried %d times before expiry, want 1", list)
	}

	clock.advance(time.Second)
	mustList(t, cache, alice)
	if list, _ := backend.calls(); list != 2 {
		t.Fatalf("queried %d times after expiry, want 2", list)
	}
}

func TestWriteInvalidatesSoNextReadSeesIt(t *testing.T) {
	cache, _, _ := newTestCache(t)
	mustList(t, cache, alice)

	mustAdd(t, cache, alice, "Dad")

	rows := mustList(t, cache, alice)
	if len(rows) != 1 || rows[0].Name != "Dad" {
		t.Fatalf("got %+v, want the new person", rows)
	}
}

func TestFailedWriteStillInvalidates(t *testing.T) {
	cache, backend, _ := newTestCache(t)
	mustList(t, cache, alice)

	backend.addErr = errors.New("timeout after commit")
	if _, err := cache.AddPerson(ctx, alice, "Dad", time.Now()); err == nil {
		t.Fatal("expected the store's error to be returned")
	}

	mustList(t, cache, alice)
	if list, _ := backend.calls(); list != 2 {
		t.Fatalf("queried %d times, want 2: a failed write must drop the entry", list)
	}
}

func TestCustomersAreCachedSeparately(t *testing.T) {
	cache, backend, _ := newTestCache(t)
	mustAdd(t, cache, alice, "Mum")
	mustAdd(t, cache, bob, "Brother")

	if rows := mustList(t, cache, alice); len(rows) != 1 || rows[0].Name != "Mum" {
		t.Fatalf("alice got %+v", rows)
	}
	if rows := mustList(t, cache, bob); len(rows) != 1 || rows[0].Name != "Brother" {
		t.Fatalf("bob got %+v", rows)
	}

	mustAdd(t, cache, bob, "Sister")
	mustList(t, cache, alice)
	if list, _ := backend.calls(); list != 2 {
		t.Fatalf("queried %d times, want 2: bob's write must not drop alice's entry", list)
	}
}

func TestCallerCannotChangeCachedRows(t *testing.T) {
	cache, _, _ := newTestCache(t)
	mustAdd(t, cache, alice, "Mum")

	first := mustList(t, cache, alice)
	first[0].Name = "changed by handler"
	first[0].Age.Years = 99

	if second := mustList(t, cache, alice); second[0].Name != "Mum" || second[0].Age.Years != 0 {
		t.Fatalf("cached row was modified through a returned slice: %+v", second[0])
	}
}

// A read that queried before a write committed must not put its stale rows in the cache after the write invalidated the key.
func TestReadRacingAWriteDoesNotCacheStaleRows(t *testing.T) {
	cache, backend, _ := newTestCache(t)

	queried := make(chan struct{})
	release := make(chan struct{})
	backend.beforeList = func() {
		close(queried)
		<-release
	}

	done := make(chan []model.People)
	go func() {
		rows, _ := cache.ListPeople(ctx, alice)
		done <- rows
	}()
	<-queried
	backend.mu.Lock()
	backend.beforeList = nil
	backend.mu.Unlock()

	mustAdd(t, cache, alice, "Dad")
	close(release)
	<-done

	if rows := mustList(t, cache, alice); len(rows) != 1 {
		t.Fatalf("got %d rows after the write, want 1: stale rows were cached", len(rows))
	}
}

func TestDatabaseErrorsAreNotCached(t *testing.T) {
	cache, backend, _ := newTestCache(t)
	backend.listErr = errors.New("connection reset")
	if _, err := cache.ListPeople(ctx, alice); err == nil {
		t.Fatal("expected the store's error")
	}

	backend.listErr = nil
	if _, err := cache.ListPeople(ctx, alice); err != nil {
		t.Fatalf("error was cached: %v", err)
	}
}

func TestUserLookupsAreCachedButMissesAreNot(t *testing.T) {
	cache, backend, _ := newTestCache(t)

	if _, err := cache.GetUserByUsername(ctx, "alice"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if err := cache.CreateUser(ctx, alice, "alice", "hash"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		user, err := cache.GetUserByUsername(ctx, "alice")
		if err != nil || user.CAN != alice {
			t.Fatalf("got %+v, %v", user, err)
		}
	}
	if _, user := backend.calls(); user != 2 {
		t.Fatalf("user queried %d times, want 2 (the miss and the first hit)", user)
	}
}

func TestCachedEmptyListIsNotNil(t *testing.T) {
	cache, _, _ := newTestCache(t)
	mustList(t, cache, alice)

	if rows := mustList(t, cache, alice); rows == nil {
		t.Fatal("cached empty list came back nil, which the API would send as null")
	}
}
