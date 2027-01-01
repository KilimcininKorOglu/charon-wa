package middleware

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"

	"github.com/labstack/echo/v4"
)

// keyDB is a database without any API key, or one that refuses connections.
type keyDB struct{ refuse bool }

func (d keyDB) Driver() driver.Driver { return nil }
func (d keyDB) Connect(context.Context) (driver.Conn, error) {
	if d.refuse {
		return nil, errors.New("connection refused")
	}
	return emptyConn{&sessionConn{}}, nil
}

type emptyConn struct{ *sessionConn }

func (emptyConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &sessionRows{done: true, row: make([]driver.Value, 10)}, nil
}

// A client gives up when its key is invalid. A database failure must not look
// like that, and the operator must find it in the log.
func TestAPIKeyCheckSeparatesFailureFromRefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		refuse bool
		status int
		code   string
	}{
		"unknown key":      {false, http.StatusUnauthorized, "INVALID_API_KEY"},
		"database refuses": {true, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE"},
	} {
		for kind, middleware := range map[string]echo.MiddlewareFunc{"outbox": APIKeyAuthMiddleware(), "api": SessionOrAPIKeyMiddleware()} {
			t.Run(name+" "+kind, func(t *testing.T) {
				logged := useKeyDB(t, keyDB{refuse: tc.refuse})
				e := echo.New()
				e.GET("/", func(echo.Context) error {
					t.Error("the handler ran without a valid key")
					return nil
				}, middleware)
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("X-API-Key", "hwa_00000000000000000000000000000000")
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
					t.Errorf("answer = %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
				}
				if strings.Contains(rec.Body.String(), "refused") {
					t.Errorf("the answer shows the internal error: %s", rec.Body)
				}
				if got := strings.Contains(logged.String(), "connection refused"); got != tc.refuse {
					t.Errorf("log = %q, want the database error: %v", logged, tc.refuse)
				}
			})
		}
	}
}

// useKeyDB installs the database and returns what is logged until the test ends.
func useKeyDB(t *testing.T, stub keyDB) *bytes.Buffer {
	t.Helper()
	previous, logged := database.AppDB, &bytes.Buffer{}
	database.AppDB = sql.OpenDB(stub)
	output := log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() {
		log.SetOutput(output)
		if err := database.AppDB.Close(); err != nil {
			t.Errorf("close stub database: %v", err)
		}
		database.AppDB = previous
	})
	return logged
}
