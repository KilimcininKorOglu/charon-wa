package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// APIKeyAuthMiddleware validates X-API-Key header and sets user context
func APIKeyAuthMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			apiKey := c.Request().Header.Get("X-API-Key")
			if apiKey == "" {
				return c.JSON(http.StatusUnauthorized, map[string]any{
					"success": false,
					"message": "API key required",
					"error": map[string]string{
						"code": "API_KEY_REQUIRED",
					},
				})
			}
			return serveWithAPIKey(c, apiKey, next)
		}
	}
}

// AcceptBearerKey lets a client send its API key as "Authorization: Bearer", the only
// header that many AI applications can set.
func AcceptBearerKey(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		header := c.Request().Header
		scheme, key, _ := strings.Cut(header.Get(echo.HeaderAuthorization), " ")
		if header.Get("X-API-Key") == "" && strings.EqualFold(scheme, "Bearer") {
			header.Set("X-API-Key", strings.TrimSpace(key))
		}
		return next(c)
	}
}

// serveWithAPIKey runs next as the owner of the key. A key that could not be
// checked is not an invalid key: a client gives up after 401, but it can repeat
// the request after 503.
func serveWithAPIKey(c echo.Context, apiKey string, next echo.HandlerFunc) error {
	key, err := model.ValidateAPIKey(c.Request().Context(), apiKey)
	if errors.Is(err, model.ErrInvalidAPIKey) {
		rememberWorkerKey(c, apiKey, false)
		return c.JSON(http.StatusUnauthorized, map[string]any{
			"success": false,
			"message": "Invalid or disabled API key",
			"error":   map[string]string{"code": "INVALID_API_KEY"},
		})
	}
	if err != nil {
		log.Printf("API key validation error: %v", err)
		return c.JSON(http.StatusServiceUnavailable, map[string]any{
			"success": false,
			"message": "The API key could not be checked. Try again later",
			"error":   map[string]string{"code": "AUTH_UNAVAILABLE"},
		})
	}

	rememberWorkerKey(c, apiKey, key.Role == "admin")

	// Update last used timestamp (async, don't block)
	go model.UpdateAPIKeyLastUsed(context.Background(), key.ID)

	// Set same context keys as session middleware for handler compatibility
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
