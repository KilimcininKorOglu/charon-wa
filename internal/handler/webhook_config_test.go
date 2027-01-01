package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

const (
	storedHook   = "https://example.com/hook?token=abc"
	storedSecret = "stored-signing-key"
)

// seedWebhook stores an instance with a webhook that the user 7 and the viewer 8
// may use.
func seedWebhook(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES
		(7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'viewer')`)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, webhook_url, webhook_secret) VALUES ('hooked', $1, $2)`, storedHook, storedSecret)
	dbtest.MustExec(t, `INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'hooked'), (8, 'hooked')`)
	service.InvalidateWebhookCache("hooked")
	t.Cleanup(func() { service.InvalidateWebhookCache("hooked") })
}

// setWebhook sends a body to the webhook route of the instance.
func setWebhook(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("instanceId")
	c.SetParamValues("hooked")
	if err := SetWebhookConfig(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatalf("handler: %v", err)
	}
	return rec
}

// Everybody who may set the webhook of an instance sees where its messages go.
// The URL can hold a token, so a viewer does not see it, and nobody sees the
// secret in a list.
func TestInstanceListShowsTheWebhook(t *testing.T) {
	seedWebhook(t)
	for _, tc := range []struct {
		claims *service.Claims
		shown  bool
	}{
		{&service.Claims{UserID: 1, Role: "admin"}, true},
		{&service.Claims{UserID: 7, Role: "user"}, true},
		{&service.Claims{UserID: 8, Role: "viewer"}, false},
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?all=true", nil), rec)
		c.Set("user_claims", tc.claims)
		if err := GetAllInstances(c); err != nil {
			t.Fatal(err)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"instanceId":"hooked"`) {
			t.Fatalf("%s: the instance is not listed: %s", tc.claims.Role, body)
		}
		if shown := strings.Contains(body, `"webhookUrl":"`+storedHook+`"`); shown != tc.shown {
			t.Errorf("%s: webhook shown = %v, want %v: %s", tc.claims.Role, shown, tc.shown, body)
		}
		if strings.Contains(body, storedSecret) {
			t.Errorf("%s: the list holds the secret", tc.claims.Role)
		}
	}
}

// storedWebhook returns the webhook that the delivery of a message uses.
func storedWebhook(t *testing.T) (string, string) {
	t.Helper()
	config, err := service.GetWebhookConfig("hooked")
	if err != nil {
		t.Fatal(err)
	}
	return config.URL, config.Secret
}

func TestEmptyURLRemovesTheWebhook(t *testing.T) {
	seedWebhook(t)
	if url, _ := storedWebhook(t); url != storedHook { // fills the cache
		t.Fatalf("webhook = %q before the removal", url)
	}
	if rec := setWebhook(t, `{"url":""}`); rec.Code != http.StatusOK {
		t.Fatalf("remove: %d %s, want 200", rec.Code, rec.Body)
	}
	if url, secret := storedWebhook(t); url != "" || secret != "" {
		t.Errorf("webhook %q with secret %q remains after the removal", url, secret)
	}
}

// A request that does not name the URL, or names an unusable one, must not
// remove or change the webhook.
func TestInvalidWebhookRequestChangesNothing(t *testing.T) {
	seedWebhook(t)
	for _, body := range []string{`{}`, `{"secret":"new"}`, `{"url":null}`, `{"url":"http://127.0.0.1/x"}`, `{"url":" "}`, `{"url":7}`} {
		if rec := setWebhook(t, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, rec.Code, rec.Body)
		}
	}
	if url, secret := storedWebhook(t); url != storedHook || secret != storedSecret {
		t.Errorf("a refused request changed the webhook to %q with secret %q", url, secret)
	}
}
