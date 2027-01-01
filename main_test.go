package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v4"
)

// The rate limiter and the handlers answer on their own. The error handler must
// not append a second body to such a response.
func TestErrorHandlerKeepsAWrittenResponse(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	e.POST("/login", func(c echo.Context) error { return c.NoContent(http.StatusOK) }, newAuthLimiter())

	var rec *httptest.ResponseRecorder
	for range 6 {
		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/login", nil))
	}
	if rec.Code != http.StatusTooManyRequests || !json.Valid(rec.Body.Bytes()) {
		t.Errorf("status = %d, want 429 with one body; body: %s", rec.Code, rec.Body)
	}
}

// A few wrong passwords, or colleagues behind the same address, must not keep a
// user signed in on a shared computer. Each route still has its own limit.
func TestLoginsDoNotUseUpTheLogout(t *testing.T) {
	e := echo.New()
	registerAuthRoutes(e)
	post := func(path string) int {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		return rec.Code
	}
	for range 6 {
		post("/login")
	}
	if code := post("/login"); code != http.StatusTooManyRequests {
		t.Errorf("login after 6 logins = %d, want 429", code)
	}
	if code := post("/logout"); code != http.StatusOK {
		t.Errorf("logout after 7 logins = %d, want 200", code)
	}
	for range 5 {
		post("/logout")
	}
	if code := post("/logout"); code != http.StatusTooManyRequests {
		t.Errorf("logout after 6 logouts = %d, want 429", code)
	}
}

// A link from the web UI to another site must not tell that site the address of
// the admin panel.
func TestOtherSitesDoNotLearnThePanelAddress(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	if got := serveGet(e, "/instances", nil).Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
}

// An uploaded SVG can carry a script, so every URL that reaches it must carry
// the upload security headers. A URL without the slash after the prefix must
// not reach the file, because the headers match on the prefix with the slash.
func TestUploadsAreServedOnlyWithSecurityHeaders(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("uploads", "avatars"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("uploads", "avatars", "x.svg"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	e.Use(uploadSecurityHeaders)
	staticGetHead(e, "/uploads", "./uploads")

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(method, "/uploads/avatars/x.svg", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s with the slash: status = %d, want 200", method, rec.Code)
		}
		if got := rec.Header().Get("Content-Disposition"); got != "attachment" {
			t.Errorf("%s with the slash: Content-Disposition = %q, want attachment", method, got)
		}

		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(method, "/uploadsavatars/x.svg", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s without the slash: status = %d, want 404", method, rec.Code)
		}
	}
}
