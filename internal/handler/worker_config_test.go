package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// callWorkerConfig runs a worker config handler as an admin and returns the
// "data" object of the answer.
func callWorkerConfig(t *testing.T, handler echo.HandlerFunc, id, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	c.Set("user_claims", &service.Claims{UserID: 1, Role: "admin"})
	if err := handler(c); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	var answer struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	return answer.Data
}

// A client that reads a config and sends it back must not change it, so the
// answer uses the same field types as the request.
func TestWorkerConfigWebhookURLIsText(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin');
		INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application) VALUES (1, 1, 'without', 'c', '*');
		INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application, webhook_url) VALUES (2, 1, 'with', 'c', '*', 'https://8.8.8.8/hook')`)

	for id, want := range map[string]string{"1": "", "2": "https://8.8.8.8/hook"} {
		read := callWorkerConfig(t, GetWorkerConfig, id, "")
		if read["webhook_url"] != want {
			t.Errorf("config %s: webhook_url = %v, want %q", id, read["webhook_url"], want)
		}
		body, err := json.Marshal(read)
		if err != nil {
			t.Fatal(err)
		}
		if saved := callWorkerConfig(t, UpdateWorkerConfig, id, string(body)); saved["webhook_url"] != want {
			t.Errorf("config %s: webhook_url = %v after it was sent back, want %q", id, saved["webhook_url"], want)
		}
	}
}
