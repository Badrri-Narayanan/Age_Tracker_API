package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"main/store"

	_ "github.com/lib/pq"
)

// These tests need a Postgres server: set TEST_DATABASE_URL to a connection string for a user that may create databases.
// Each case gets its own throwaway database.

func testDatabase(t *testing.T, name string) *sql.DB {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	admin, err := sql.Open("postgres", base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	dbName := fmt.Sprintf("migrate_test_%s_%d", name, time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + dbName); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(base)
	u.Path = "/" + dbName
	conn, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		if admin, err := sql.Open("postgres", base); err == nil {
			admin.Exec("DROP DATABASE IF EXISTS " + dbName)
			admin.Close()
		}
	})
	return conn
}

func runScript(t *testing.T, conn *sql.DB, path string) {
	t.Helper()
	script, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(string(script)); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// migrateAndCheck runs the migrations twice (the second run must be a no-op) and then exercises the
// schema through the real store, including per-CAN isolation.
func migrateAndCheck(t *testing.T, conn *sql.DB) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, conn); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	s := store.NewPostgres(conn)
	for _, u := range []struct{ can, name string }{{"1111111111", "alice"}, {"2222222222", "bob"}} {
		if err := s.CreateUser(ctx, u.can, u.name, "hash"); err != nil {
			t.Fatalf("create %s: %v", u.name, err)
		}
	}
	if err := s.CreateUser(ctx, "3333333333", "alice", "hash"); err != store.ErrDuplicate {
		t.Fatalf("duplicate username: got %v", err)
	}
	if got, err := s.GetUserByUsername(ctx, "bob"); err != nil || got.CAN != "2222222222" {
		t.Fatalf("get bob: %+v %v", got, err)
	}

	dob := time.Date(1960, 5, 1, 0, 0, 0, 0, time.UTC)
	for _, can := range []string{"1111111111", "2222222222"} {
		if _, err := s.AddPerson(ctx, can, "Mum", dob); err != nil {
			t.Fatalf("add for %s: %v", can, err)
		}
	}
	if _, err := s.AddPerson(ctx, "1111111111", "Mum", dob); err != store.ErrDuplicate {
		t.Fatalf("duplicate person: got %v", err)
	}
	people, err := s.ListPeople(ctx, "1111111111")
	if err != nil || len(people) != 1 || people[0].Name != "Mum" || !people[0].DateOfBirth.Equal(dob) {
		t.Fatalf("alice's people: %+v %v", people, err)
	}

	var overloads int
	conn.QueryRow("SELECT count(*) FROM pg_proc WHERE proname IN ('get_list_of_people', 'add_people')").Scan(&overloads)
	if overloads != 2 {
		t.Fatalf("expected one version of each function, found %d", overloads)
	}
}

func TestMigrateFreshDatabase(t *testing.T) {
	migrateAndCheck(t, testDatabase(t, "fresh"))
}

func TestMigrateSingleUserDatabase(t *testing.T) {
	conn := testDatabase(t, "single_user")
	runScript(t, conn, "testdata/single_user_schema.sql")
	runScript(t, conn, "testdata/single_user_functions.sql")

	migrateAndCheck(t, conn)

	var orphans int
	conn.QueryRow("SELECT count(*) FROM people WHERE can IS NULL").Scan(&orphans)
	if orphans != 5 {
		t.Fatalf("existing people should be kept without an owner, found %d", orphans)
	}
}

func TestMigrateDatabaseUpgradedByHand(t *testing.T) {
	conn := testDatabase(t, "by_hand")
	runScript(t, conn, "testdata/single_user_schema.sql")
	runScript(t, conn, "testdata/single_user_functions.sql")
	runScript(t, conn, "testdata/manual_multi_user_migration.sql")
	runScript(t, conn, "testdata/manual_multi_user_functions.sql")

	migrateAndCheck(t, conn)
}
