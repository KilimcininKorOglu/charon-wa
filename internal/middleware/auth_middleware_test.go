package middleware

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charon/database"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// sessionDB is a database/sql stub that holds one valid session and reports
// each write to the sessions table.
type sessionDB struct {
	lastActiveAt time.Time
	writes       chan string
}

func (d *sessionDB) Connect(context.Context) (driver.Conn, error) { return &sessionConn{db: d}, nil }
func (d *sessionDB) Driver() driver.Driver                        { return nil }

type sessionConn struct{ db *sessionDB }

func (c *sessionConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported by the stub")
}
func (c *sessionConn) Close() error { return nil }
func (c *sessionConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by the stub")
}

func (c *sessionConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	now := time.Now()
	return &sessionRows{row: []driver.Value{
		int64(1), "hashed-session-id", int64(7), "operator", "user", "192.0.2.1", "test-agent",
		now.Add(-time.Hour), now.Add(time.Hour), c.db.lastActiveAt, true, "user",
	}}, nil
}

func (c *sessionConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.db.writes <- strings.TrimSpace(query)
	return driver.RowsAffected(1), nil
}

type sessionRows struct {
	row  []driver.Value
	done bool
}

func (r *sessionRows) Columns() []string { return make([]string, len(r.row)) }
func (r *sessionRows) Close() error      { return nil }
func (r *sessionRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(dest, r.row)
	return nil
}

// requestWritesSession sends one authenticated request for a session that was
// last active the given time ago, and reports whether it wrote to the database.
func requestWritesSession(t *testing.T, idle time.Duration) bool {
	t.Helper()

	stub := &sessionDB{lastActiveAt: time.Now().Add(-idle), writes: make(chan string, 1)}
	previous := database.AppDB
	database.AppDB = sql.OpenDB(stub)
	t.Cleanup(func() {
		if err := database.AppDB.Close(); err != nil {
			t.Errorf("close stub database: %v", err)
		}
		database.AppDB = previous
	})

	e := echo.New()
	e.GET("/api/me", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) }, SessionOrAPIKeyMiddleware())
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "raw-token"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	// The write is asynchronous.
	select {
	case query := <-stub.writes:
		if !strings.HasPrefix(query, "UPDATE sessions") {
			t.Fatalf("unexpected write: %s", query)
		}
		return true
	case <-time.After(300 * time.Millisecond):
		return false
	}
}

func setSessionExpiry(t *testing.T, value string) {
	t.Helper()
	t.Setenv("SESSION_EXPIRY", value)
	service.InitSessionConfig()
}

// README: session writes happen at most once every 5 minutes per session, and
// an active session must still slide forward.
func TestSessionTouchIsLimitedToFiveMinutes(t *testing.T) {
	setSessionExpiry(t, "168h")

	if requestWritesSession(t, time.Minute) {
		t.Error("a session active 1 minute ago was written again")
	}
	if !requestWritesSession(t, 6*time.Minute) {
		t.Error("a session active 6 minutes ago was not extended")
	}
}

// A session lifetime below the 5-minute window must still be extended while the
// user is active, or the user is logged out mid-use.
func TestShortSessionIsExtendedBeforeItExpires(t *testing.T) {
	setSessionExpiry(t, "2m")

	if !requestWritesSession(t, 90*time.Second) {
		t.Error("an active session with a 2-minute lifetime was not extended after 90 seconds")
	}
}
