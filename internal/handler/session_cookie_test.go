package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/config"

	"github.com/labstack/echo/v4"
)

// README: a session in use lasts up to 30 days, so the browser must keep the
// cookie that long. The cookie must also stay out of reach of scripts, plain
// HTTP and other sites.
func TestSessionCookieOutlivesSlidingExpiry(t *testing.T) {
	previous := config.CookieSecure
	config.CookieSecure = true
	t.Cleanup(func() { config.CookieSecure = previous })

	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/login", nil), rec)
	setSessionCookie(c, "raw-token")

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]

	const thirtyDays = 30 * 24 * 60 * 60
	if cookie.MaxAge != thirtyDays {
		t.Errorf("Max-Age = %d, want %d", cookie.MaxAge, thirtyDays)
	}
	if cookie.Name != "session" || cookie.Value != "raw-token" || cookie.Path != "/" {
		t.Errorf("unexpected cookie: %v", cookie)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie lost a protection: %v", cookie)
	}
}
