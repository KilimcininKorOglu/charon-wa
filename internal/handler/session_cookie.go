package handler

import (
	"net/http"

	"charon/config"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

// setSessionCookie stores the session token in the browser for the longest time
// a session can live. The database row decides when the session really expires,
// so a cookie with the sliding lifetime would log out a user whose session was
// extended.
func setSessionCookie(c echo.Context, rawToken string) {
	// Secure reads COOKIE_SECURE, which defaults to true. It exists so local
	// development over plain http can still log in. HttpOnly and SameSite=Strict
	// are unconditional.
	// #nosec G124
	cookie := &http.Cookie{ // nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
		Name:     "session",
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(model.AbsoluteSessionLifetime.Seconds()),
	}
	c.SetCookie(cookie)
}

func clearSessionCookie(c echo.Context) {
	// Same COOKIE_SECURE reasoning as setSessionCookie.
	// #nosec G124
	cookie := &http.Cookie{ // nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
		Name:     "session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	}
	c.SetCookie(cookie)
}
