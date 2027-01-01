package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"charon/database"
)

// statementRecorder is a database/sql stub that reports each executed
// statement. The first one fails, as during a short database outage.
type statementRecorder struct {
	statements chan string
	failed     bool
}

func (r *statementRecorder) Connect(context.Context) (driver.Conn, error) { return r, nil }
func (r *statementRecorder) Driver() driver.Driver                        { return nil }
func (r *statementRecorder) Close() error                                 { return nil }
func (r *statementRecorder) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported by the stub")
}
func (r *statementRecorder) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by the stub")
}

func (r *statementRecorder) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	// The same runs also delete old login failures, which have a test of their own.
	if strings.Contains(query, "login_failures") {
		return driver.RowsAffected(0), nil
	}
	r.statements <- query
	if !r.failed {
		r.failed = true
		return nil, errors.New("database is unavailable")
	}
	return driver.RowsAffected(3), nil
}

// Expired sessions are deleted at startup and then on every interval, also
// after a failed run. A session that has not expired must never match.
func TestSessionCleanupRunsAtStartupAndRepeats(t *testing.T) {
	recorder := &statementRecorder{statements: make(chan string)}
	previous := database.AppDB
	database.AppDB = sql.OpenDB(recorder)

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runSessionCleanup(ctx, 20*time.Millisecond)
	}()

	for run := 1; run <= 3; run++ {
		select {
		case statement := <-recorder.statements:
			got := strings.Join(strings.Fields(statement), " ")
			if got != "DELETE FROM sessions WHERE expires_at < NOW()" {
				t.Errorf("run %d executed %q", run, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("cleanup run %d did not happen", run)
		}
	}

	cancel()
	waitForStop(t, recorder, finished)
	if err := database.AppDB.Close(); err != nil {
		t.Errorf("close stub database: %v", err)
	}
	database.AppDB = previous
}

// waitForStop drains a run that started before the cancellation.
func waitForStop(t *testing.T, recorder *statementRecorder, finished chan struct{}) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-finished:
			return
		case <-recorder.statements:
		case <-deadline:
			t.Fatal("cleanup kept running after the cancellation")
		}
	}
}
