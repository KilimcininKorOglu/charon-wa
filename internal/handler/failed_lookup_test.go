package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// openWith asks for a WebSocket with a session cookie and returns the status.
func openWith(t *testing.T, session string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Cookie", "session="+session)
	rec := httptest.NewRecorder()
	if err := WebSocketHandler(ws.NewHub())(echo.New().NewContext(req, rec)); !errors.Is(err, ErrResponseWritten) {
		t.Errorf("error = %v, want a written refusal", err)
	}
	return rec.Code
}

// A failed query says nothing about a record or a login. A client that gets 404 or 401
// gives up, or sends the user to the login page.
func TestFailedLookupIsAServerError(t *testing.T) {
	useAuditData(t)
	session := newSession(t, 1)
	calls := map[string]auditCall{
		"user":           {handle: GetUser, params: map[string]string{"id": "1"}},
		"profile":        {handle: GetCurrentUser},
		"profile change": {handle: UpdateCurrentUser, body: `{"full_name":"n"}`},
		"webhook":        {handle: SetWebhookConfig, body: `{"url":""}`, params: map[string]string{"instanceId": "a"}},
	}
	for name, call := range calls {
		if status := call.send(t, true, "test").Code; status != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, status)
		}
	}
	for name, call := range map[string]auditCall{
		"user":    {handle: GetUser, params: map[string]string{"id": "99"}},
		"webhook": {handle: SetWebhookConfig, body: `{"url":""}`, params: map[string]string{"instanceId": "none"}},
	} {
		if status := call.send(t, true, "test").Code; status != http.StatusNotFound {
			t.Errorf("missing %s: status = %d, want 404", name, status)
		}
	}
	if status := openWith(t, "unknown"); status != http.StatusUnauthorized {
		t.Errorf("socket with an unknown session: status = %d, want 401", status)
	}

	closeDatabases(t)
	for name, call := range calls {
		if status := call.send(t, true, "test").Code; status != http.StatusInternalServerError {
			t.Errorf("%s without a database: status = %d, want 500", name, status)
		}
	}
	if status := openWith(t, session); status != http.StatusInternalServerError {
		t.Errorf("socket without a database: status = %d, want 500", status)
	}
}
