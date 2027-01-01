package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
	"charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// keyOf stores a user with the role and returns a new API key of this user.
func keyOf(t *testing.T, id int, role string) (rawKey string, keyID int) {
	t.Helper()
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES ($1::int, $2::text, $2 || '@example.com', 'x', $2, true)`, id, role)
	rawKey, key, err := model.CreateAPIKey(t.Context(), id, "key", "")
	if err != nil {
		t.Fatal(err)
	}
	return rawKey, key.ID
}

func sendWith(e *echo.Echo, method, path, body string, header map[string]string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	for name, value := range header {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code
}

// The owner deletes a leaked key and believes that the access has ended. A key must
// therefore not create another key, nor delete the keys of the owner.
func TestAPIKeyCannotManageKeys(t *testing.T) {
	dbtest.UseSchema(t)
	rawKey, keyID := keyOf(t, 1, "admin")
	e := echo.New()
	registerAPIRoutes(e, e.Group("/api", middleware.SessionOrAPIKeyMiddleware()), ws.NewHub())
	keys := func() (count int) {
		if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM api_keys`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	withKey := map[string]string{"X-API-Key": rawKey}
	path := "/api/api-keys/" + strconv.Itoa(keyID)
	if status := sendWith(e, http.MethodPost, "/api/api-keys", `{"name":"second"}`, withKey); status != http.StatusForbidden {
		t.Errorf("creation with a key = %d, want 403", status)
	}
	if status := sendWith(e, http.MethodDelete, path, "", withKey); status != http.StatusForbidden {
		t.Errorf("deletion with a key = %d, want 403", status)
	}
	if count := keys(); count != 1 {
		t.Errorf("%d keys after the refusals, want 1", count)
	}

	token, err := service.CreateUserSession(&model.User{ID: 1, PasswordHash: sql.NullString{String: "x", Valid: true}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	withSession := map[string]string{"Cookie": "session=" + token}
	if status := sendWith(e, http.MethodPost, "/api/api-keys", `{"name":"second"}`, withSession); status != http.StatusCreated {
		t.Errorf("creation with a session = %d, want 201", status)
	}
	if status := sendWith(e, http.MethodDelete, path, "", withSession); status != http.StatusOK {
		t.Errorf("deletion with a session = %d, want 200", status)
	}
	if count := keys(); count != 1 {
		t.Errorf("%d keys, want only the second", count)
	}
}

// The outbox worker sends the messages of all users from one address and gives each user
// a share. Everybody can send its header, so only the key of an admin lifts the limit.
func TestOnlyTheOutboxWorkerIsNotLimited(t *testing.T) {
	dbtest.UseSchema(t)
	adminKey, adminKeyID := keyOf(t, 1, "admin")
	userKey, _ := keyOf(t, 2, "user")
	t.Setenv("CORS_ALLOW_ORIGINS", "https://example.com")
	t.Setenv("RATE_LIMIT_BURST", "10")
	e := newServerWithLimits(t)
	// refused counts the 429 answers of 40 requests that arrive at once from a new address.
	address := 0
	refusedAt := func(path string, header map[string]string) (count int) {
		address++
		for range 40 {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.RemoteAddr = "192.0.2." + strconv.Itoa(address) + ":1"
			for name, value := range header {
				req.Header.Set(name, value)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code == http.StatusTooManyRequests {
				count++
			}
		}
		return count
	}
	refused := func(header map[string]string) int { return refusedAt("/api/api-keys", header) }

	for name, header := range map[string]map[string]string{
		"no key":                       {helper.OutboxWorkerHeader: "1"},
		"an unknown key":               {helper.OutboxWorkerHeader: "1", "X-API-Key": "hwa_" + strings.Repeat("0", 32)},
		"the key of a user":            {helper.OutboxWorkerHeader: "1", "X-API-Key": userKey},
		"an admin key without headers": {"X-API-Key": adminKey},
	} {
		if count := refused(header); count == 0 {
			t.Errorf("%s: no request was refused", name)
		}
	}
	worker := map[string]string{helper.OutboxWorkerHeader: "1", "X-API-Key": adminKey}
	if count := refused(worker); count != 0 {
		t.Errorf("%d requests of the worker were refused", count)
	}
	// No login check runs there, so the server cannot notice a deleted key.
	if count := refusedAt("/missing.js", worker); count == 0 {
		t.Error("the key lifts the limit outside of the API")
	}
	dbtest.MustExec(t, `UPDATE users SET role = 'user' WHERE id = 1`)
	if count := refused(worker); count == 0 {
		t.Error("the key of a former admin is still not limited")
	}
	dbtest.MustExec(t, `UPDATE users SET role = 'admin' WHERE id = 1`)
	refused(worker) // the key has the rights of the worker again
	dbtest.MustExec(t, `DELETE FROM api_keys WHERE id = $1`, adminKeyID)
	if count := refused(worker); count == 0 {
		t.Error("the deleted key is still not limited")
	}
}
