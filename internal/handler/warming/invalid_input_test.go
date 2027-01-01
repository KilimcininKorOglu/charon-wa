package warming

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

const storedRoom = "00000000-0000-0000-0000-000000000001"

// seedInvalidInput stores user 2 with an online and an offline account, an offline
// account of someone else, an auto-reply room and a template.
func seedInvalidInput(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES
			(1, 'admin', '1@example.com', 'x', 'admin'), (2, 'user', '2@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, status) VALUES ('on', 'online'), ('off', 'offline'), ('foreign', 'offline');
		INSERT INTO user_instances (user_id, instance_id) VALUES (2, 'on'), (2, 'off');
		INSERT INTO warming_scripts (id, title, category, created_by) VALUES (5, 's', 'casual', 2);
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, whitelisted_number, created_by)
			VALUES ('00000000-0000-0000-0000-000000000001', 'r', 'on', '', 5, 'STOPPED', 'HUMAN_VS_BOT', '919000000000', 2);
		INSERT INTO warming_templates (id, category, name, structure, created_by) VALUES (900, 'c', 'n', '[]', 2);`)
}

// warmingState returns every stored room and template as text.
func warmingState(t *testing.T) string {
	t.Helper()
	var state string
	if err := database.AppDB.QueryRow(`SELECT
		(SELECT string_agg(r::text, '|' ORDER BY id) FROM warming_rooms r) ||
		(SELECT string_agg(w::text, '|' ORDER BY id) FROM warming_templates w)`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

type invalidCase struct {
	handle     echo.HandlerFunc
	id, body   string
	admin      bool
	wantStatus int
	wantText   string
}

// requireInvalid sends the request and expects the refusal with its reason.
func requireInvalid(t *testing.T, tc invalidCase) {
	t.Helper()
	before := warmingState(t)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(tc.id)
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if tc.admin {
		c.Set("user_id", int64(1))
		c.Set("role", "admin")
	}
	if err := tc.handle(c); !errors.Is(err, handler.ErrResponseWritten) {
		t.Errorf("error = %v, want a written refusal", err)
	}
	if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantText) {
		t.Errorf("answer = %d %s, want %d with %q", rec.Code, rec.Body, tc.wantStatus, tc.wantText)
	}
	if after := warmingState(t); after != before {
		t.Errorf("stored data changed from %s to %s", before, after)
	}
}

// The user can correct a room only when the answer names the wrong value.
func TestInvalidRoomAnswersWithTheReason(t *testing.T) {
	human := func(sender, rest string) string {
		return `{"name":"n","senderInstanceId":"` + sender + `","scriptId":5,"roomType":"HUMAN_VS_BOT"` + rest + `}`
	}
	const number = `,"whitelistedNumber":"+919000000001"`
	for name, tc := range map[string]invalidCase{
		"offline account":      {CreateWarmingRoom, "", human("off", number), false, 400, "not online"},
		"unknown account":      {CreateWarmingRoom, "", human("nope", number), true, 404, "not found"},
		"foreign account":      {CreateWarmingRoom, "", human("foreign", number), false, 403, "no access"},
		"no number":            {CreateWarmingRoom, "", human("on", ""), false, 400, "whitelistedNumber"},
		"wrong number":         {CreateWarmingRoom, "", human("on", `,"whitelistedNumber":"abc"`), false, 400, "whitelistedNumber"},
		"delays reversed":      {CreateWarmingRoom, "", human("on", number+`,"replyDelayMin":9,"replyDelayMax":3`), false, 400, "replyDelayMax"},
		"unknown type":         {CreateWarmingRoom, "", `{"name":"n","senderInstanceId":"on","scriptId":5,"roomType":"X"}`, false, 400, "roomType"},
		"update: changed type": {UpdateWarmingRoom, storedRoom, `{"name":"n","scriptId":5,"roomType":"BOT_VS_BOT"}`, false, 400, "roomType"},
		"update: wrong number": {UpdateWarmingRoom, storedRoom, `{"name":"n","scriptId":5,"whitelistedNumber":"abc"}`, false, 400, "whitelistedNumber"},
	} {
		t.Run(name, func(t *testing.T) {
			seedInvalidInput(t)
			requireInvalid(t, tc)
		})
	}
}

// A template has many lines, so the answer names the line and the field.
func TestInvalidTemplateAnswersWithTheReason(t *testing.T) {
	for name, line := range map[string]string{
		"no type":      `{"actorRole":"ACTOR_A","messageOptions":["a"]}`,
		"unknown type": `{"actorRole":"ACTOR_A","messageOptions":["a"],"messageType":"X"}`,
	} {
		t.Run(name, func(t *testing.T) {
			seedInvalidInput(t)
			body := `{"category":"c","name":"new","structure":[` + line + `]}`
			requireInvalid(t, invalidCase{CreateWarmingTemplate, "", body, false, 400, "line 1: messageType"})
			requireInvalid(t, invalidCase{UpdateWarmingTemplate, "900", body, false, 400, "line 1: messageType"})
		})
	}
}
