package warming

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/handler"
	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// Two customers can have a contact in common. An auto-reply room of one on the
// own WhatsApp account must not stop the other, also in a database that still has
// the index of an older version.
func TestUsersCanAnswerTheSameContact(t *testing.T) {
	const own = "00000000-0000-0000-0000-000000000002"
	const room = `{"name":"r3","senderInstanceId":"b","scriptId":5,"roomType":"HUMAN_VS_BOT","whitelistedNumber":"+919000000000","intervalMinSeconds":5,"intervalMaxSeconds":9,"replyDelayMin":1,"replyDelayMax":2}`
	for name, tc := range map[string]struct {
		handle echo.HandlerFunc
		body   string
	}{
		"restart":  {RestartWarmingRoom, ""},
		"activate": {UpdateRoomStatus, `{"status":"ACTIVE"}`},
		"update":   {UpdateWarmingRoom, room},
		"create":   {CreateWarmingRoom, room},
	} {
		t.Run(name, func(t *testing.T) {
			dbtest.UseSchema(t)
			dbtest.MustExec(t, `
				CREATE UNIQUE INDEX IF NOT EXISTS idx_unique_active_human_room ON warming_rooms (whitelisted_number)
					WHERE status = 'ACTIVE' AND room_type = 'HUMAN_VS_BOT' AND whitelisted_number IS NOT NULL;
				INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'user'), (2, 'b', 'b@example.com', 'x', 'user');
				INSERT INTO instances (instance_id, status) VALUES ('a', 'online'), ('b', 'online');
				INSERT INTO user_instances (user_id, instance_id) VALUES (1, 'a'), (2, 'b');
				INSERT INTO warming_scripts (id, title, category, created_by) VALUES (4, 's', 'casual', 1), (5, 's', 'casual', 2);
				INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, status, room_type, whitelisted_number, created_by)
					VALUES ('r1', 'a', '', 4, 'ACTIVE', 'HUMAN_VS_BOT', '919000000000', 1);`)
			helper.InitCustomSchema()
			dbtest.MustExec(t, `INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, whitelisted_number, created_by)
				VALUES ($1, 'r2', 'b', '', 5, 'STOPPED', 'HUMAN_VS_BOT', '919000000000', 2)`, own)

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetParamNames("id")
			c.SetParamValues(own)
			c.Set("user_id", int64(2))
			c.Set("role", "user")
			if err := tc.handle(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
				t.Fatal(err)
			}
			if rec.Code >= http.StatusBadRequest {
				t.Errorf("answer = %d %s, want success", rec.Code, rec.Body)
			}
		})
	}
}
