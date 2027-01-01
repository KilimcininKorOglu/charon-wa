package dbtest

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"charon/database"
	"charon/internal/helper"
)

// UseSchema points database.AppDB and database.OutboxDB at a new PostgreSQL
// schema of TEST_DATABASE_URL until the test ends. The schema holds the real
// tables of the application and no rows, and no other schema is touched. The
// test is skipped without that variable.
func UseSchema(t *testing.T) *sql.DB {
	t.Helper()
	target := os.Getenv("TEST_DATABASE_URL")
	if target == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	name := fmt.Sprintf("charon_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	admin := open(t, target)
	if _, err := admin.Exec("CREATE SCHEMA " + name); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	db := open(t, parsed.String())

	previousApp, previousOutbox := database.AppDB, database.OutboxDB
	database.AppDB, database.OutboxDB = db, db
	t.Cleanup(func() { database.AppDB, database.OutboxDB = previousApp, previousOutbox })
	helper.InitCustomSchema()
	return db
}

// MustExec runs a statement that prepares or changes the data of a test.
func MustExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := database.AppDB.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func open(t *testing.T, target string) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", target)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return db
}
