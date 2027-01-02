package warming

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// Two active rooms cannot answer the same number. The user must learn the
// reason, so the answer is a conflict and not a server error.
func TestRoomWithATakenNumberIsAConflict(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin')`)
	dbtest.MustExec(t, `INSERT INTO warming_scripts (id, title, category, created_by) VALUES (5, 's', 'casual', 1)`)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, status) VALUES ('a', 'online')`)
	const active, stopped = "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	dbtest.MustExec(t, `INSERT INTO warming_rooms
		(id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, whitelisted_number, created_by) VALUES
		($1, 'r1', 'a', '', 5, 'ACTIVE', 'HUMAN_VS_BOT', '905550000000', 1),
		($2, 'r2', 'a', '', 5, 'STOPPED', 'HUMAN_VS_BOT', '905550000000', 1)`, active, stopped)

	const room = `{"name":"r2","senderInstanceId":"a","scriptId":5,"roomType":"HUMAN_VS_BOT","whitelistedNumber":"+905550000000","intervalMinSeconds":5,"intervalMaxSeconds":9,"replyDelayMin":1,"replyDelayMax":2}`
	for name, tc := range map[string]struct {
		handler echo.HandlerFunc
		body    string
	}{
		"restart":  {RestartWarmingRoom, ""},
		"activate": {UpdateRoomStatus, `{"status":"ACTIVE"}`},
		"update":   {UpdateWarmingRoom, room},
		"create":   {CreateWarmingRoom, room},
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(stopped)
		c.Set("user_id", int64(1))
		c.Set("role", "admin")
		if err := tc.handler(c); err == nil {
			t.Errorf("%s: the handler accepted the request", name)
		}
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already uses this number") {
			t.Errorf("%s: %d %s, want 409 with the reason", name, rec.Code, rec.Body)
		}
	}

	var rooms, running int
	if err := db.QueryRow(`SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'ACTIVE') FROM warming_rooms`).Scan(&rooms, &running); err != nil {
		t.Fatal(err)
	}
	if rooms != 2 || running != 1 {
		t.Errorf("%d rooms with %d active, want 2 with 1", rooms, running)
	}
}
