package main

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// The web UI is a private admin panel, so no search engine may list any of its
// addresses. An error answer and a picture can be listed too.
func TestNoAnswerMayBeIndexed(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	for path, status := range map[string]int{
		"/login":                  http.StatusOK,
		"/instances":              http.StatusOK,
		"/favicon.svg":            http.StatusOK,
		"/uploads/avatars/x.webp": http.StatusOK,
		"/assets/index-old.js":    http.StatusNotFound,
		"/api/me":                 http.StatusUnauthorized,
	} {
		rec := serveGet(e, path, nil)
		if got := rec.Header().Get("X-Robots-Tag"); rec.Code != status || got != "noindex" {
			t.Errorf("%s: %d with X-Robots-Tag %q, want %d with noindex", path, rec.Code, got, status)
		}
	}
}

// A search engine obeys noindex only on a page that it may load, so the real
// robots.txt must be served and must not block anything.
func TestRobotsFileLetsCrawlersReadNoindex(t *testing.T) {
	rules, err := os.ReadFile("web/public/robots.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(rules)) {
		if value, found := strings.CutPrefix(line, "Disallow:"); found && strings.TrimSpace(value) != "" {
			t.Errorf("robots.txt blocks %q", value)
		}
	}

	e := newCacheTestServer(t, "1000")
	if err := os.WriteFile("web/dist/robots.txt", rules, 0o600); err != nil {
		t.Fatal(err)
	}
	rec := serveGet(e, "/robots.txt", nil)
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") || rec.Body.String() != string(rules) {
		t.Errorf("robots.txt: %q as %q, want the file as text/plain", rec.Body, got)
	}
}

// A page address of the web UI has no file extension. The page in place of a
// missing file would look like a valid sitemap or picture to a crawler.
func TestMissingFileIsNotAnsweredWithThePage(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	for path, status := range map[string]int{
		"/sitemap.xml":     http.StatusNotFound,
		"/llms.txt":        http.StatusNotFound,
		"/old/picture.png": http.StatusNotFound,
		// An MCP client reads this one as the description of a login with OAuth.
		"/.well-known/oauth-protected-resource": http.StatusNotFound,
		"/warming/rooms":                        http.StatusOK,
		"/an-unknown-page":                      http.StatusOK,
		"/login?next=a.txt":                     http.StatusOK,
	} {
		if rec := serveGet(e, path, nil); rec.Code != status {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, status)
		}
	}
}
