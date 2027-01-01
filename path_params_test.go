package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// By RFC 3986 an encoded character in a path means the same as the character. The
// web UI encodes the @ of a contact, and other clients the + of a number.
func TestEncodedPathParametersAreDecoded(t *testing.T) {
	t.Setenv("CORS_ALLOW_ORIGINS", "https://example.com")
	t.Setenv("RATE_LIMIT_BURST", "100")
	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	setupMiddleware(e)
	e.GET("/api/contacts/:instanceId/:jid/mutual-groups", func(c echo.Context) error {
		return c.String(http.StatusOK, c.Param("instanceId")+" "+c.Param("jid"))
	})

	for path, want := range map[string]string{
		"a/1@s.whatsapp.net":     "a 1@s.whatsapp.net",
		"a/1%40s.whatsapp.net":   "a 1@s.whatsapp.net",
		"a/+919000000000":        "a +919000000000",
		"a/%2B919000000000":      "a +919000000000",
		"a%2Fb/%2B919000000000":  "a/b +919000000000",
		"a/100%2525%40lid":       "a 100%25@lid", // decoded once only
		"a/%C5%9F%40example.com": "a ş@example.com",
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/contacts/"+path+"/mutual-groups", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("%s: %d %q, want %q", path, rec.Code, rec.Body, want)
		}
	}
}

// The file server decodes the path itself. A second decoding would open a way out
// of the directory of the uploads.
func TestEncodedPathStaysInTheUploads(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	if err := os.WriteFile("secret.txt", []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/uploads/%2e%2e%2fsecret.txt", "/uploads/..%2Fsecret.txt", "/uploads/%252e%252e%252fsecret.txt", "/uploads/%40/../../secret.txt"} {
		if rec := serveGet(e, path, nil); strings.Contains(rec.Body.String(), "secret") && rec.Code == http.StatusOK {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body)
		}
	}
	if rec := serveGet(e, "/uploads/avatars%2Fx.webp", nil); rec.Code != http.StatusOK {
		t.Errorf("encoded path of a real file: status = %d, want 200", rec.Code)
	}
}
