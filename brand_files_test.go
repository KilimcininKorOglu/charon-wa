package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"charon/config"
)

// A chat app shows the picture of a link only when the page names its complete
// address, and the address of the server is known only at run time.
func TestPageNamesTheCompleteAddressOfItsPicture(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	page := `<meta property="og:image" content="/og-image.png" />`
	if err := os.WriteFile("web/dist/index.html", []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := config.PublicURL
	t.Cleanup(func() { config.PublicURL = previous })

	config.PublicURL = "https://charon.example.com"
	first := serveGet(e, "/login", nil)
	if want := `content="https://charon.example.com/og-image.png"`; !strings.Contains(first.Body.String(), want) {
		t.Errorf("page = %q, want %q in it", first.Body, want)
	}

	// A cache must not keep the page with the old address.
	config.PublicURL = "https://new.example.com"
	second := serveGet(e, "/login", map[string]string{"If-None-Match": first.Header().Get("ETag")})
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), "https://new.example.com/og-image.png") {
		t.Errorf("after an address change: %d %q, want the page with the new address", second.Code, second.Body)
	}
}

// The browser and the chat apps load these files from the site address. Any
// other unknown path answers with the page, which is no picture.
func TestBrandFilesAreServedAsPictures(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	const picture = "\x00\x00\x01\x00picture" // starts like an ICO file, whose type Go reads from the content
	for path, contentType := range map[string]string{
		"/favicon.svg":          "image/svg+xml",
		"/favicon.ico":          "image/",
		"/apple-touch-icon.png": "image/png",
		"/og-image.png":         "image/png",
	} {
		if err := os.WriteFile("web/dist"+path, []byte(picture), 0o600); err != nil {
			t.Fatal(err)
		}
		rec := serveGet(e, path, nil)
		checkCacheControl(t, path, rec, http.StatusOK, "public, max-age=3600")
		if got := rec.Header().Get("Content-Type"); rec.Body.String() != picture || !strings.HasPrefix(got, contentType) {
			t.Errorf("%s: %q as %q, want the picture as %s", path, rec.Body, got, contentType)
		}
		head := httptest.NewRecorder()
		e.ServeHTTP(head, httptest.NewRequest(http.MethodHead, path, nil))
		if head.Code != http.StatusOK {
			t.Errorf("HEAD %s: status = %d, want 200", path, head.Code)
		}
	}
}

// A chat app that loads the shared site address must get the page with the
// picture, although it does not ask for HTML. Monitors keep the health check.
func TestSiteAddressGivesThePageToLinkPreviews(t *testing.T) {
	useUnreachableDatabase(t)
	e := newCacheTestServer(t, "1000")
	registerHealthRoutes(e)
	for agent, status := range map[string]int{
		"WhatsApp/2.24.6.77 A": http.StatusOK,
		"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)": http.StatusOK,
		"Twitterbot/1.0":                http.StatusOK,
		"TelegramBot (like TwitterBot)": http.StatusOK,
		"curl/8.7.1":                    http.StatusServiceUnavailable,
		"Uptime-Kuma/1.23":              http.StatusServiceUnavailable,
	} {
		rec := serveGet(e, "/", map[string]string{"User-Agent": agent, "Accept": "*/*"})
		if rec.Code != status {
			t.Errorf("%s: status = %d, want %d", agent, rec.Code, status)
		}
	}
}
