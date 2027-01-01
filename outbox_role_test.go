package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	customMiddleware "charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// An API key keeps working after its owner becomes a viewer, and a viewer has
// no write access. The key must still read.
func TestViewerCannotQueueMessages(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user')`)
	rawKey, _, err := model.CreateAPIKey(context.Background(), 7, "k", "")
	if err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	registerAPIRoutes(e, e.Group("/api", customMiddleware.SessionOrAPIKeyMiddleware()), ws.NewHub())
	status := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", rawKey)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Code
	}
	const message = `{"destination":"+919000000000","message":"m","application":"crm"}`

	for _, step := range []struct {
		role    string
		enqueue bool
		queued  int
	}{{"user", true, 2}, {"viewer", false, 2}} {
		dbtest.MustExec(t, `UPDATE users SET role = $1 WHERE id = 7`, step.role)
		for path, body := range map[string]string{
			"/api/outbox/enqueue":       message,
			"/api/outbox/enqueue-batch": `{"messages":[` + message + `]}`,
		} {
			got := status(http.MethodPost, path, body)
			if accepted := got/100 == 2; accepted != step.enqueue || (!accepted && got != http.StatusForbidden) {
				t.Errorf("%s as %s: status = %d", path, step.role, got)
			}
		}
		if got := status(http.MethodGet, "/api/outbox/messages", ""); got != http.StatusOK {
			t.Errorf("read as %s: status = %d, want 200", step.role, got)
		}
		var queued int
		if err := db.QueryRow(`SELECT COUNT(*) FROM outbox`).Scan(&queued); err != nil {
			t.Fatal(err)
		}
		if queued != step.queued {
			t.Errorf("as %s: %d messages in the queue, want %d", step.role, queued, step.queued)
		}
	}
}
