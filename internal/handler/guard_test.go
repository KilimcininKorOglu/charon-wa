package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// A refused request must stop at the refusal: the client gets one response and
// nothing is stored. A handler that continues writes to the database, sends a
// second body or panics on the missing value.
func TestRefusedRequestStopsAtTheGuard(t *testing.T) {
	admin := &service.Claims{UserID: 1, Role: "admin"}
	user := &service.Claims{UserID: 7, Role: "user"}

	cases := map[string]struct {
		handler echo.HandlerFunc
		claims  *service.Claims
		param   string
		value   string
		body    string
		status  int
	}{
		"unknown role":       {UpdateUser, admin, "id", "2", `{"role":"emperor"}`, http.StatusBadRequest},
		"demote yourself":    {UpdateUser, admin, "id", "1", `{"role":"viewer"}`, http.StatusBadRequest},
		"foreign circle":     {CreateWorkerConfig, user, "id", "", `{"worker_name":"w","circle":"other","application":"*"}`, http.StatusForbidden},
		"private webhook":    {SetWebhookConfig, user, "instanceId", "i", `{"url":"http://127.0.0.1:9/hook"}`, http.StatusBadRequest},
		"session is missing": {SendMessage, user, "instanceId", "i", `{"to":"905551234567","message":"m"}`, http.StatusNotFound},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dbtest.RefuseWrites(t)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetParamNames(tc.param)
			c.SetParamValues(tc.value)
			c.Set("user_claims", tc.claims)
			c.Set("user_id", tc.claims.UserID)
			c.Set("role", tc.claims.Role)

			if err := tc.handler(c); err == nil {
				t.Error("handler returned nil after a refusal")
			}
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
			if !json.Valid(rec.Body.Bytes()) {
				t.Errorf("the response holds more than one body: %s", rec.Body)
			}
		})
	}
}
