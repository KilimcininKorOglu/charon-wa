package handler

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// createWorker sends the default config with the given changes as an admin.
func createWorker(t *testing.T, changes map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	fields := map[string]any{"worker_name": "w", "circle": "c", "application": "*"}
	maps.Copy(fields, changes)
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", &service.Claims{UserID: 1, Role: "admin"})
	if err := CreateWorkerConfig(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

// An instance can have a circle of 255 characters, and its messages need a worker. A
// longer value must name its field. The limit counts characters, not bytes.
func TestWorkerConfigTakesEveryCircleOfAnInstance(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin');
		ALTER TABLE outbox_worker_config ALTER COLUMN circle TYPE VARCHAR(50)`) // as in older versions
	helper.InitCustomSchema()

	for field, value := range map[string]string{
		"worker_name":    strings.Repeat("ş", 101),
		"circle":         strings.Repeat("ş", 256),
		"webhook_url":    "https://example.com/" + strings.Repeat("a", 236),
		"webhook_secret": strings.Repeat("s", 256),
	} {
		if rec := createWorker(t, map[string]any{field: value}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), field) {
			t.Errorf("long %s: %d %s, want 400 with its name", field, rec.Code, rec.Body)
		}
	}
	var n int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM outbox_worker_config`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d configs (%v) after the refusals, want none", n, err)
	}

	longest := map[string]any{"worker_name": strings.Repeat("ş", 100), "circle": strings.Repeat("ş", 255)}
	if rec := createWorker(t, longest); rec.Code != http.StatusCreated {
		t.Errorf("longest values: %d %s, want 201", rec.Code, rec.Body)
	}
}
