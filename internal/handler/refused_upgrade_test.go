package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// A client that forgets the upgrade, or a page of a foreign origin, gets one answer.
// The status in the log of the server must be the one that the client got.
func TestRefusedUpgradeIsAnsweredOnce(t *testing.T) {
	var logged int
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			err := next(c)
			logged = c.Response().Status
			return err
		}
	}, middleware.Gzip()) // as in the real server
	e.HTTPErrorHandler = func(err error, c echo.Context) {
		if !c.Response().Committed {
			t.Errorf("no answer was written: %v", err)
		}
	}
	e.GET("/", func(c echo.Context) error {
		_, err := upgradeSocket(c)
		return err
	})

	for name, tc := range map[string]struct {
		header map[string]string
		status int
	}{
		"no upgrade":     {nil, http.StatusBadRequest},
		"foreign origin": {map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "AAAAAAAAAAAAAAAAAAAAAA==", "Origin": "https://evil.example"}, http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		for key, value := range tc.header {
			req.Header.Set(key, value)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.status || logged != tc.status {
			t.Errorf("%s: status = %d, logged = %d, want %d", name, rec.Code, logged, tc.status)
		}
		if want := http.StatusText(tc.status) + "\n"; rec.Body.String() != want {
			t.Errorf("%s: body = %q, want one answer", name, rec.Body.String())
		}
	}
}
