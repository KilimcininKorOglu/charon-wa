package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	customMiddleware "charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// A user can own keys and then become a viewer. The owner must be able to stop a leaked
// key, but not create one or delete the key of another user.
func TestViewerDeletesOnlyOwnKeys(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'viewer'), (8, 'u8', 'u8@example.com', 'x', 'user');
		INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix) VALUES (1, 7, 'own', 'h1', 'hwa_1'), (2, 8, 'foreign', 'h2', 'hwa_2')`)
	user, err := model.GetUserByID(7)
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateUserSession(user, "192.0.2.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	registerAPIRoutes(e, e.Group("/api", customMiddleware.SessionOrAPIKeyMiddleware()), ws.NewHub())

	for _, step := range []struct {
		method, path, body string
		want, keys         int
	}{
		{http.MethodPost, "/api/api-keys", `{"name":"new"}`, http.StatusForbidden, 2},
		{http.MethodDelete, "/api/api-keys/2", "", http.StatusNotFound, 2},
		{http.MethodDelete, "/api/api-keys/1", "", http.StatusOK, 1},
	} {
		req := httptest.NewRequest(step.method, step.path, strings.NewReader(step.body))
		req.Header.Set("Cookie", "session="+token)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != step.want {
			t.Errorf("%s %s: status = %d, want %d", step.method, step.path, rec.Code, step.want)
		}
		var keys int
		if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM api_keys`).Scan(&keys); err != nil {
			t.Fatal(err)
		}
		if keys != step.keys {
			t.Errorf("after %s %s: %d keys, want %d", step.method, step.path, keys, step.keys)
		}
	}
}
