package database

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The worker reads only the configured outbox database. When that one does not
// answer, the API must not start, because it would accept messages that nobody
// sends. InitOutboxDB ends the process, so it runs in a second one.
func TestStartStopsWithoutTheConfiguredOutboxDatabase(t *testing.T) {
	const marker = "TEST_UNREACHABLE_OUTBOX"
	if url := os.Getenv(marker); url != "" {
		InitOutboxDB(url)
		return
	}

	// The last password holds characters that a URL needs in percent-encoded form.
	for name, url := range map[string]string{
		"no answer":   "postgres://u:Synthetic@127.0.0.1:1/x?sslmode=disable",
		"invalid URL": "postgres://u:Synthetic%Secret@127.0.0.1:1/x?sslmode=disable",
	} {
		t.Run(name, func(t *testing.T) {
			// #nosec G204 -- the test starts its own binary.
			cmd := exec.Command(os.Args[0], "-test.run=^TestStartStopsWithoutTheConfiguredOutboxDatabase$")
			cmd.Env = append(os.Environ(), marker+"="+url)
			output, err := cmd.CombinedOutput()
			if _, failed := errors.AsType[*exec.ExitError](err); !failed {
				t.Fatalf("the start went on (%v): %s", err, output)
			}
			if !strings.Contains(strings.ToUpper(string(output)), "OUTBOX") {
				t.Errorf("the log does not name the database: %s", output)
			}
			if strings.Contains(string(output), "Synthetic") {
				t.Errorf("the log holds the password: %s", output)
			}
		})
	}
}

// Without an own URL the queue is in the app database.
func TestOutboxUsesTheAppDatabaseByDefault(t *testing.T) {
	previousApp, previousOutbox := AppDB, OutboxDB
	t.Cleanup(func() { AppDB, OutboxDB = previousApp, previousOutbox })
	AppDB, OutboxDB = &sql.DB{}, nil

	InitOutboxDB("")
	if OutboxDB != AppDB {
		t.Error("the outbox does not use the app database")
	}
}
