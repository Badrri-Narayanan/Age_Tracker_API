package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"main/auth"
	"main/model"
	"main/store"

	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	mu     sync.Mutex
	users  map[string]store.User
	people map[string][]model.People
	nextID int
}

func newFakeStore() *fakeStore {
	return &fakeStore{users: map[string]store.User{}, people: map[string][]model.People{}}
}

func (f *fakeStore) CreateUser(_ context.Context, can, username, hash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.users[username]; ok {
		return store.ErrDuplicate
	}
	f.users[username] = store.User{CAN: can, Username: username, PasswordHash: hash}
	return nil
}

func (f *fakeStore) GetUserByUsername(_ context.Context, username string) (store.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[username]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) ListPeople(_ context.Context, can string) ([]model.People, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]model.People{}, f.people[can]...), nil
}

func (f *fakeStore) AddPerson(_ context.Context, can, name string, dob time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.people[can] {
		if p.Name == name {
			return 0, store.ErrDuplicate
		}
	}
	f.nextID++
	f.people[can] = append(f.people[can], model.People{Id: f.nextID, Name: name, DateOfBirth: dob})
	return int64(f.nextID), nil
}

type testServer struct {
	t      *testing.T
	router *gin.Engine
}

func newTestServer(t *testing.T) *testServer {
	gin.SetMode(gin.TestMode)
	tokens, err := auth.NewTokenManager("0123456789abcdef0123456789abcdef", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return &testServer{t: t, router: NewRouter(newFakeStore(), tokens, "0")}
}

func (s *testServer) do(method, path, token string, body interface{}) (int, map[string]interface{}, []byte) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	var obj map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &obj)
	return rec.Code, obj, rec.Body.Bytes()
}

// signUp registers and logs in, returning the CAN and access token.
func (s *testServer) signUp(username string) (string, string) {
	code, reg, _ := s.do(http.MethodPost, "/auth/register", "", model.Credentials{Username: username, Password: "s3cret-pass"})
	if code != http.StatusCreated {
		s.t.Fatalf("register %s: %d %v", username, code, reg)
	}
	code, login, _ := s.do(http.MethodPost, "/auth/login", "", model.Credentials{Username: username, Password: "s3cret-pass"})
	if code != http.StatusOK {
		s.t.Fatalf("login %s: %d %v", username, code, login)
	}
	if login["can"] != reg["can"] {
		s.t.Fatalf("login CAN %v differs from registered CAN %v", login["can"], reg["can"])
	}
	return reg["can"].(string), login["access_token"].(string)
}

func peopleNames(body []byte) []string {
	var list []model.People
	json.Unmarshal(body, &list)
	names := []string{}
	for _, p := range list {
		names = append(names, p.Name)
	}
	return names
}

func TestRegistrationAssignsDistinctCANs(t *testing.T) {
	s := newTestServer(t)
	aliceCAN, _ := s.signUp("alice")
	bobCAN, _ := s.signUp("bob")
	if !auth.IsValidCAN(aliceCAN) || aliceCAN == bobCAN {
		t.Fatalf("CANs %q and %q", aliceCAN, bobCAN)
	}
}

func TestRegistrationValidation(t *testing.T) {
	s := newTestServer(t)
	s.signUp("alice")
	cases := []struct {
		name string
		body interface{}
		want int
	}{
		{"duplicate username, different case", model.Credentials{Username: "ALICE", Password: "another-pass"}, http.StatusConflict},
		{"short password", model.Credentials{Username: "carol", Password: "short"}, http.StatusBadRequest},
		{"bad username", model.Credentials{Username: "a b", Password: "long-enough"}, http.StatusBadRequest},
		{"not json", "nope", http.StatusBadRequest},
	}
	for _, c := range cases {
		if code, _, _ := s.do(http.MethodPost, "/auth/register", "", c.body); code != c.want {
			t.Errorf("%s: got %d want %d", c.name, code, c.want)
		}
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	s := newTestServer(t)
	s.signUp("alice")
	for _, creds := range []model.Credentials{{Username: "alice", Password: "wrong-pass"}, {Username: "nobody", Password: "s3cret-pass"}} {
		code, body, _ := s.do(http.MethodPost, "/auth/login", "", creds)
		if code != http.StatusUnauthorized || body["access_token"] != nil {
			t.Errorf("%s: got %d %v", creds.Username, code, body)
		}
	}
}

func TestPeopleEndpointsNeedAValidToken(t *testing.T) {
	s := newTestServer(t)
	can, _ := s.signUp("alice")
	for _, token := range []string{"", "not-a-jwt"} {
		if code, _, _ := s.do(http.MethodGet, "/customers/"+can+"/people", token, nil); code != http.StatusUnauthorized {
			t.Errorf("token %q: got %d", token, code)
		}
	}
}

func TestUserSeesOnlyTheirOwnPeople(t *testing.T) {
	s := newTestServer(t)
	aliceCAN, aliceToken := s.signUp("alice")
	bobCAN, bobToken := s.signUp("bob")

	if code, _, _ := s.do(http.MethodPost, "/customers/"+aliceCAN+"/people", aliceToken, model.UserInfo{Name: "Alice Mum", DateOfBirth: "1960-05-01"}); code != http.StatusCreated {
		t.Fatalf("alice add: %d", code)
	}
	if code, _, _ := s.do(http.MethodPost, "/customers/"+bobCAN+"/people", bobToken, model.UserInfo{Name: "Bob Dad", DateOfBirth: "1958-02-03"}); code != http.StatusCreated {
		t.Fatalf("bob add: %d", code)
	}
	// The same name is fine under a different CAN.
	if code, _, _ := s.do(http.MethodPost, "/customers/"+bobCAN+"/people", bobToken, model.UserInfo{Name: "Alice Mum", DateOfBirth: "1960-05-01"}); code != http.StatusCreated {
		t.Fatalf("bob add same name: %d", code)
	}

	_, _, body := s.do(http.MethodGet, "/customers/"+aliceCAN+"/people", aliceToken, nil)
	if got := peopleNames(body); len(got) != 1 || got[0] != "Alice Mum" {
		t.Fatalf("alice sees %v", got)
	}
	_, _, body = s.do(http.MethodGet, "/customers/"+bobCAN+"/people", bobToken, nil)
	if got := peopleNames(body); len(got) != 2 {
		t.Fatalf("bob sees %v", got)
	}
}

func TestCrossCANRequestsAreRefused(t *testing.T) {
	s := newTestServer(t)
	aliceCAN, aliceToken := s.signUp("alice")
	_, bobToken := s.signUp("bob")
	s.do(http.MethodPost, "/customers/"+aliceCAN+"/people", aliceToken, model.UserInfo{Name: "Alice Mum", DateOfBirth: "1960-05-01"})

	code, _, body := s.do(http.MethodGet, "/customers/"+aliceCAN+"/people", bobToken, nil)
	if code != http.StatusForbidden || bytes.Contains(body, []byte("Alice Mum")) {
		t.Fatalf("bob reading alice: %d %s", code, body)
	}

	code, _, _ = s.do(http.MethodPost, "/customers/"+aliceCAN+"/people", bobToken, model.UserInfo{Name: "Planted", DateOfBirth: "2000-01-01"})
	if code != http.StatusForbidden {
		t.Fatalf("bob writing to alice: %d", code)
	}
	_, _, body = s.do(http.MethodGet, "/customers/"+aliceCAN+"/people", aliceToken, nil)
	if got := peopleNames(body); len(got) != 1 {
		t.Fatalf("alice's list changed: %v", got)
	}

	if code, _, _ := s.do(http.MethodGet, "/customers/0000000000/people", bobToken, nil); code != http.StatusForbidden {
		t.Fatalf("unknown CAN: %d", code)
	}
}

func TestAddPersonValidation(t *testing.T) {
	s := newTestServer(t)
	can, token := s.signUp("alice")
	path := "/customers/" + can + "/people"
	s.do(http.MethodPost, path, token, model.UserInfo{Name: "Mum", DateOfBirth: "1960-05-01"})
	cases := []struct {
		name string
		body model.UserInfo
		want int
	}{
		{"duplicate", model.UserInfo{Name: "Mum", DateOfBirth: "1960-05-01"}, http.StatusConflict},
		{"blank name", model.UserInfo{Name: "  ", DateOfBirth: "1960-05-01"}, http.StatusBadRequest},
		{"bad date", model.UserInfo{Name: "Dad", DateOfBirth: "01/05/1960"}, http.StatusBadRequest},
		{"future date", model.UserInfo{Name: "Dad", DateOfBirth: "2999-01-01"}, http.StatusBadRequest},
	}
	for _, c := range cases {
		if code, _, _ := s.do(http.MethodPost, path, token, c.body); code != c.want {
			t.Errorf("%s: got %d want %d", c.name, code, c.want)
		}
	}
}

func TestCORSPreflightAllowsAuthorizationHeader(t *testing.T) {
	s := newTestServer(t)
	req := httptest.NewRequest(http.MethodOptions, "/customers/1234567890/people", nil)
	req.Header.Set("Origin", "https://example.github.io")
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Headers", "authorization")
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatalf("preflight refused Authorization: %v", rec.Header())
	}
}
