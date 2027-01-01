package warming

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// A user who does not own a room, a script or a template gets one refusal, and
// the handler does not go on to read or change it. The stub database holds no
// rows, so the caller owns nothing and a script to read does not exist.
func TestForeignWarmingObjectIsRefused(t *testing.T) {
	const room = "00000000-0000-0000-0000-00000000000a"
	cases := map[string]struct {
		handler echo.HandlerFunc
		names   []string
		values  []string
		body    string
		status  int
	}{
		"read room":       {GetWarmingRoomByID, []string{"id"}, []string{room}, "", http.StatusForbidden},
		"delete room":     {DeleteWarmingRoom, []string{"id"}, []string{room}, "", http.StatusForbidden},
		"read lines":      {GetAllWarmingScriptLines, []string{"scriptId"}, []string{"1"}, "", http.StatusNotFound},
		"delete line":     {DeleteWarmingScriptLine, []string{"scriptId", "id"}, []string{"1", "1"}, "", http.StatusForbidden},
		"update script":   {UpdateWarmingScript, []string{"id"}, []string{"1"}, `{"title":"t"}`, http.StatusForbidden},
		"update template": {UpdateWarmingTemplate, []string{"id"}, []string{"1"}, `{"category":"c","name":"n","structure":[]}`, http.StatusForbidden},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dbtest.RefuseWrites(t)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetParamNames(tc.names...)
			c.SetParamValues(tc.values...)
			c.Set("user_id", int64(7))
			c.Set("role", "user")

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
