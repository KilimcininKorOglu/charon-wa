package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/internal/middleware"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// A client reads message and error.code of every refusal, whichever part of the server
// wrote it.
func TestEveryErrorHasTheSameForm(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	signIn := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("user_claims", &service.Claims{UserID: 7, Role: c.QueryParam("role")})
			return next(c)
		}
	}
	ok := func(c echo.Context) error { return c.NoContent(http.StatusOK) }
	e.GET("/broken", func(echo.Context) error { return errors.New("pq: secret") })
	e.GET("/large", func(echo.Context) error { return echo.ErrStatusRequestEntityTooLarge })
	e.GET("/role", ok, signIn, middleware.RequireRole("admin"))
	e.GET("/instance", ok, signIn, middleware.RequireInstanceAccess())
	e.GET("/anonymous-role", ok, middleware.RequireRole("admin"))
	e.GET("/anonymous-instance", ok, middleware.RequireInstanceAccess())

	for _, tc := range []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodGet, "/none", 404, "NOT_FOUND"},
		{http.MethodPost, "/role", 405, "METHOD_NOT_ALLOWED"},
		{http.MethodGet, "/large", 413, "REQUEST_ENTITY_TOO_LARGE"},
		{http.MethodGet, "/broken", 500, "INTERNAL_SERVER_ERROR"},
		{http.MethodGet, "/role?role=viewer", 403, "FORBIDDEN"},
		{http.MethodGet, "/instance?role=viewer", 403, "FORBIDDEN"},
		{http.MethodGet, "/instance?role=user", 400, "BAD_REQUEST"},
		{http.MethodGet, "/anonymous-role", 401, "UNAUTHORIZED"},
		{http.MethodGet, "/anonymous-instance", 401, "UNAUTHORIZED"},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		var answer struct {
			Success *bool  `json:"success"`
			Message string `json:"message"`
			Error   struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Errorf("%s: %v: %s", tc.path, err, rec.Body)
			continue
		}
		if rec.Code != tc.status || answer.Success == nil || *answer.Success || answer.Message == "" || answer.Message == "pq: secret" || answer.Error.Code != tc.code {
			t.Errorf("%s: %d %s, want %d with a message and %s", tc.path, rec.Code, rec.Body, tc.status, tc.code)
		}
	}
}
