package middleware

import (
	"context"
	"log"
	"net/http"
	"time"

	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// maxTouchInterval bounds how often an active session is written to the
// database.
const maxTouchInterval = 5 * time.Minute

// touchSessionIfDue extends the sliding expiry in the background when the last
// write is old enough. The interval never exceeds half the session lifetime, so
// a short SESSION_EXPIRY cannot log out an active user.
func touchSessionIfDue(session *model.AuthSession) {
	expiry := service.GetSessionExpiry()
	if time.Since(session.LastActiveAt) < min(maxTouchInterval, expiry/2) {
		return
	}

	go func() {
		if err := model.TouchAuthSession(session.SessionID, expiry); err != nil {
			log.Printf("Failed to touch session: %v", err)
		}
	}()
}

// SessionOrAPIKeyMiddleware accepts either a session cookie (UI clients) or an
// X-API-Key header (server-to-server clients such as the outbox worker).
// If the X-API-Key header is present, it is validated first; otherwise the
// session cookie path is used. Both paths set identical context keys so
// downstream handlers and middleware (RequireAdmin, RequireInstanceAccess,
// RequireRole, RequirePhoneNumberAccess) behave identically.
func SessionOrAPIKeyMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if apiKey := c.Request().Header.Get("X-API-Key"); apiKey != "" {
				key, err := model.ValidateAPIKey(c.Request().Context(), apiKey)
				if err != nil {
					return c.JSON(http.StatusUnauthorized, map[string]any{
						"success": false,
						"message": "Invalid or disabled API key",
						"error":   map[string]string{"code": "INVALID_API_KEY"},
					})
				}

				go model.UpdateAPIKeyLastUsed(context.Background(), key.ID)

				claims := &service.Claims{
					UserID:   int64(key.UserID),
					Username: key.Username,
					Role:     key.Role,
				}
				c.Set("user_claims", claims)
				c.Set("user_id", claims.UserID)
				c.Set("username", claims.Username)
				c.Set("role", claims.Role)
				c.Set("api_key", key)

				return next(c)
			}

			cookie, err := c.Cookie("session")
			if err != nil || cookie.Value == "" {
				return c.JSON(http.StatusUnauthorized, map[string]any{
					"success": false,
					"message": "Authentication required",
					"error":   map[string]string{"code": "UNAUTHORIZED"},
				})
			}

			session, err := service.ValidateSession(cookie.Value)
			if err != nil {
				if err == model.ErrSessionNotFound || err == model.ErrSessionExpired {
					return c.JSON(http.StatusUnauthorized, map[string]any{
						"success": false,
						"message": "Session expired or invalid",
						"error":   map[string]string{"code": "SESSION_EXPIRED"},
					})
				}
				if err == model.ErrUserInactive {
					return c.JSON(http.StatusUnauthorized, map[string]any{
						"success": false,
						"message": "Account is disabled",
						"error":   map[string]string{"code": "USER_INACTIVE"},
					})
				}
				log.Printf("Session validation error: %v", err)
				return c.JSON(http.StatusInternalServerError, map[string]any{
					"success": false,
					"message": "Internal server error",
				})
			}

			touchSessionIfDue(session)

			claims := &service.Claims{
				UserID:   session.UserID,
				Username: session.Username,
				Role:     session.Role,
			}
			c.Set("user_claims", claims)
			c.Set("user_id", session.UserID)
			c.Set("username", session.Username)
			c.Set("role", session.Role)
			c.Set("session_id", session.SessionID)

			return next(c)
		}
	}
}
