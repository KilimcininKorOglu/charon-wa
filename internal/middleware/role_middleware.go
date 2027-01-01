// internal/middleware/role_middleware.go
package middleware

import (
	"net/http"
	"slices"

	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// RequireAdmin ensures the user has an admin role
func RequireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// Get claims from context (set by session/API key middleware)
		userClaims, ok := c.Get("user_claims").(*service.Claims)
		if !ok || userClaims.Role != "admin" {
			return refuse(c, http.StatusForbidden, "FORBIDDEN", "Access denied. Admin role required.")
		}

		return next(c)
	}
}

// RequireRole ensures the user has at least one of the required roles
func RequireRole(roles ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			userClaims, ok := c.Get("user_claims").(*service.Claims)
			if !ok {
				return refuse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
			}

			roleAllowed := slices.Contains(roles, userClaims.Role)

			if !roleAllowed {
				return refuse(c, http.StatusForbidden, "FORBIDDEN", "Access denied. Insufficient permissions.")
			}

			return next(c)
		}
	}
}
