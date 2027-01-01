package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	customMiddleware "charon/internal/middleware"

	"github.com/labstack/echo/v4"
)

// newCacheTestServer builds the web server with its real middleware and a small
// web UI. Every client may send ratePerSecond requests at once.
func newCacheTestServer(t *testing.T, ratePerSecond string) *echo.Echo {
	t.Helper()
	t.Setenv("CORS_ALLOW_ORIGINS", "https://app.example.com")
	t.Setenv("RATE_LIMIT_PER_SECOND", ratePerSecond)
	t.Setenv("RATE_LIMIT_BURST", ratePerSecond)
	t.Chdir(t.TempDir())
	for path, content := range map[string]string{
		"web/dist/index.html":          "<title>UI</title>",
		"web/dist/favicon.svg":         "<svg/>",
		"web/dist/assets/index-abc.js": "export const answer = 42",
		"uploads/avatars/x.webp":       "picture",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	setupMiddleware(e)
	staticGetHead(e, "/uploads", "./uploads")
	e.Group("/api", customMiddleware.SessionOrAPIKeyMiddleware())
	registerSPARoutes(e)
	return e
}

func serveGet(e *echo.Echo, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func checkCacheControl(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("%s: status = %d, want %d", name, rec.Code, status)
	}
	if got := rec.Header().Get("Cache-Control"); got != want {
		t.Errorf("%s: Cache-Control = %q, want %q", name, got, want)
	}
}

// A browser that stores an error for the script of the web UI shows an empty
// page until the user clears the cache. No error answer may be stored.
func TestErrorAnswersAreNeverCached(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	gzip := map[string]string{"Accept-Encoding": "gzip"}
	checkCacheControl(t, "missing asset", serveGet(e, "/assets/index-old.js", nil), http.StatusNotFound, "no-store")
	checkCacheControl(t, "missing asset, gzip", serveGet(e, "/assets/index-old.js", gzip), http.StatusNotFound, "no-store")
	checkCacheControl(t, "API root without a login", serveGet(e, "/api", nil), http.StatusUnauthorized, "no-store")
	if err := os.Remove("web/dist/index.html"); err != nil {
		t.Fatal(err)
	}
	checkCacheControl(t, "page without UI files", serveGet(e, "/instances", nil), http.StatusNotFound, "no-store")

	limited := newCacheTestServer(t, "1")
	checkCacheControl(t, "first request", serveGet(limited, "/instances", nil), http.StatusOK, "public, max-age=300")
	for _, path := range []string{"/assets/index-abc.js", "/instances", "/favicon.svg", "/uploads/avatars/x.webp"} {
		checkCacheControl(t, "over the limit: "+path, serveGet(limited, path, nil), http.StatusTooManyRequests, "no-store")
	}
}

// The README promises one cache class for each kind of path.
func TestSuccessfulAnswersKeepTheirCacheClass(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	const asset = "public, max-age=31536000, immutable"
	checkCacheControl(t, "asset", serveGet(e, "/assets/index-abc.js", nil), http.StatusOK, asset)
	checkCacheControl(t, "part of an asset", serveGet(e, "/assets/index-abc.js", map[string]string{"Range": "bytes=0-3"}), http.StatusPartialContent, asset)
	checkCacheControl(t, "upload", serveGet(e, "/uploads/avatars/x.webp", nil), http.StatusOK, "private, no-cache")

	for path, class := range map[string]string{"/favicon.svg": "public, max-age=3600", "/instances": "public, max-age=300"} {
		first := serveGet(e, path, nil)
		checkCacheControl(t, path, first, http.StatusOK, class)
		etag := first.Header().Get("ETag")
		again := serveGet(e, path, map[string]string{"If-None-Match": `"other", ` + etag})
		checkCacheControl(t, path+" again", again, http.StatusNotModified, class)
		if etag == "" || again.Header().Get("ETag") != etag {
			t.Errorf("%s: ETag = %q, then %q, want the same value", path, etag, again.Header().Get("ETag"))
		}
	}
}
