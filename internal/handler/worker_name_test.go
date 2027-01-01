package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// A user has each worker name once. The answer must say that the name is the problem,
// and the stored configs must stay as they are.
func TestUsedWorkerNameIsAConflict(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin'), (2, 'b', 'b@example.com', 'x', 'admin');
		INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application) VALUES (11, 1, 'first', 'sales', '*'), (12, 1, 'second', 'sales', '*')`)
	admin := &service.Claims{UserID: 1, Role: "admin"}

	if status := createConfig(t, admin, "first"); status != http.StatusConflict {
		t.Errorf("create: status = %d, want 409", status)
	}

	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"worker_name":"first","circle":"sales","application":"*"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", admin)
	c.SetParamNames("id")
	c.SetParamValues("12")
	if err := UpdateWorkerConfig(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "name") {
		t.Errorf("rename: %d %s, want 409 that names the problem", rec.Code, rec.Body)
	}

	var names string
	if err := database.AppDB.QueryRow(`SELECT string_agg(worker_name, ',' ORDER BY id) FROM outbox_worker_config`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "first,second" {
		t.Errorf("stored names = %s, want them unchanged", names)
	}

	if status := createConfig(t, &service.Claims{UserID: 2, Role: "admin"}, "first"); status != http.StatusCreated {
		t.Errorf("same name of another user: status = %d, want 201", status)
	}
}
