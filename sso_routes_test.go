package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
)

// ssoSettings is a client of the settings with the login of one user.
type ssoSettings struct {
	e      *echo.Echo
	header map[string]string
}

func (s ssoSettings) send(method, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/system/sso", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	for name, value := range s.header {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

func sessionOf(t *testing.T, userID int64) map[string]string {
	t.Helper()
	token, err := service.CreateUserSession(&model.User{ID: userID, PasswordHash: sql.NullString{String: "x", Valid: true}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"Cookie": "session=" + token}
}

func storedSSO(t *testing.T) string {
	t.Helper()
	cfg, err := model.GetSSOConfig()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v", *cfg)
}

func useSSOSettings(t *testing.T) *echo.Echo {
	t.Helper()
	dbtest.UseSchema(t)
	e := echo.New()
	registerAPIRoutes(e, e.Group("/api", middleware.SessionOrAPIKeyMiddleware()), ws.NewHub())
	return e
}

const storedIssuer = `"issuer_url":"https://id.example.com","client_id":"charon"`

// Whoever changes the provider can sign in as everybody. A leaked key of an admin must
// not be enough for that.
func TestOnlyASignedInAdminChangesSSO(t *testing.T) {
	e := useSSOSettings(t)
	adminKey, _ := keyOf(t, 1, "admin")
	userKey, _ := keyOf(t, 2, "user")
	admin := ssoSettings{e, sessionOf(t, 1)}
	if rec := admin.send(http.MethodPost, `{`+storedIssuer+`,"client_secret":"synthetic-secret"}`); rec.Code != http.StatusOK {
		t.Fatalf("change by an admin = %d: %s", rec.Code, rec.Body)
	}
	before := storedSSO(t)

	for name, tc := range map[string]struct {
		header    map[string]string
		get, post int
	}{
		"key of an admin": {map[string]string{"X-API-Key": adminKey}, http.StatusOK, http.StatusForbidden},
		"key of a user":   {map[string]string{"X-API-Key": userKey}, http.StatusForbidden, http.StatusForbidden},
		"user":            {sessionOf(t, 2), http.StatusForbidden, http.StatusForbidden},
		"nobody":          {nil, http.StatusUnauthorized, http.StatusUnauthorized},
	} {
		client := ssoSettings{e, tc.header}
		if rec := client.send(http.MethodGet, ""); rec.Code != tc.get {
			t.Errorf("%s reads = %d, want %d", name, rec.Code, tc.get)
		} else if strings.Contains(rec.Body.String(), "synthetic-secret") {
			t.Errorf("%s sees the client secret: %s", name, rec.Body)
		}
		if rec := client.send(http.MethodPost, `{"issuer_url":"https://evil.example"}`); rec.Code != tc.post {
			t.Errorf("%s changes = %d, want %d", name, rec.Code, tc.post)
		}
	}
	if after := storedSSO(t); after != before {
		t.Errorf("stored = %s, want %s", after, before)
	}
}

// A form without the secret keeps it. The secret must not go to a new provider.
func TestClientSecretStaysWithItsProvider(t *testing.T) {
	admin := ssoSettings{useSSOSettings(t), nil}
	keyOf(t, 1, "admin")
	admin.header = sessionOf(t, 1)
	secretAfter := func(body string) string {
		t.Helper()
		if rec := admin.send(http.MethodPost, body); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "synthetic") {
			t.Fatalf("change = %d: %s", rec.Code, rec.Body)
		}
		cfg, err := model.GetSSOConfig()
		if err != nil {
			t.Fatal(err)
		}
		return cfg.ClientSecret
	}
	if got := secretAfter(`{` + storedIssuer + `,"client_secret":"synthetic-secret"}`); got != "synthetic-secret" {
		t.Errorf("new secret = %q", got)
	}
	if got := secretAfter(`{` + storedIssuer + `,"trust_email":true}`); got != "synthetic-secret" {
		t.Errorf("secret after another change = %q, want the old one", got)
	}
	if got := secretAfter(`{"issuer_url":"https://other.example.com","client_id":"charon"}`); got != "" {
		t.Errorf("secret for another provider = %q, want none", got)
	}
}

func TestInvalidSSOSettingsAreRefused(t *testing.T) {
	admin := ssoSettings{useSSOSettings(t), nil}
	keyOf(t, 1, "admin")
	admin.header = sessionOf(t, 1)
	before := storedSSO(t)
	for name, tc := range map[string]struct{ body, want string }{
		"no JSON":                   {`{`, "Invalid request body"},
		"plain HTTP":                {`{"issuer_url":"http://id.example.com"}`, "https://"},
		"login in the address":      {`{"issuer_url":"https://a:b@id.example.com"}`, "https://"},
		"query in the address":      {`{"issuer_url":"https://id.example.com?a=b"}`, "https://"},
		"long address":              {`{"issuer_url":"https://id.example.com/` + strings.Repeat("a", 500) + `"}`, "issuer_url"},
		"enabled without provider":  {`{"enabled":true}`, "issuer address and the client ID"},
		"admin as the role":         {`{"default_role":"admin"}`, "user or viewer"},
		"accounts for every domain": {`{"auto_create":true}`, "allowed email domain"},
		"domain with a wildcard":    {`{"allowed_domains":["*.com"]}`, "example.com"},
		"domain without a dot":      {`{"allowed_domains":["com"]}`, "example.com"},
		"NUL character":             {`{"client_id":"a\u0000b"}`, "invalid character"},
		"private network":           {`{"enabled":true,"issuer_url":"https://127.0.0.1:9","client_id":"c","client_secret":"s"}`, "private network"},
	} {
		if rec := admin.send(http.MethodPost, tc.body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s = %d %s, want 400 with %q", name, rec.Code, rec.Body, tc.want)
		}
	}
	if after := storedSSO(t); after != before {
		t.Errorf("stored = %s, want %s", after, before)
	}
}

// The provider reports the sign-outs of all people from one address.
func TestManyLogoutNoticesAreAccepted(t *testing.T) {
	dbtest.UseSchema(t)
	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	registerAuthRoutes(e)
	for notice := range 12 {
		if status := sendWith(e, http.MethodPost, "/auth/sso/backchannel-logout", "", nil); status != http.StatusBadRequest {
			t.Fatalf("notice %d = %d, want 400 for a missing token", notice+1, status)
		}
	}
}

// The address of the callback holds the code of the login. It must stay out of the log
// and out of every cache.
func TestSSOCodeIsNotKept(t *testing.T) {
	dbtest.UseSchema(t)
	logged := &bytes.Buffer{}
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := echo.New()
	e.Use(echomw.RequestLoggerWithConfig(echomw.RequestLoggerConfig{LogURI: true, LogMethod: true, LogStatus: true, LogValuesFunc: requestLogValues}))
	e.Use(cacheHeaders)
	registerAuthRoutes(e)

	rec := serveGet(e, "/auth/sso/callback?code=synthcode&state=synthstate", nil)
	checkCacheControl(t, "callback", rec, http.StatusFound, "no-store")
	checkCacheControl(t, "status", serveGet(e, "/auth/sso", nil), http.StatusOK, "no-store")
	if text := logged.String(); !strings.Contains(text, "/auth/sso/callback") || strings.Contains(text, "synth") {
		t.Errorf("log = %s, want the path without the code", text)
	}
}
