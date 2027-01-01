package warming

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

// recordCall is a request for one record.
type recordCall struct {
	handle    echo.HandlerFunc
	param, id string
}

func (call recordCall) statusFor(t *testing.T, userID int64) int {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	c.SetParamNames(call.param)
	c.SetParamValues(call.id)
	c.Set("user_id", userID)
	c.Set("role", "user")
	if err := call.handle(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

// closeDatabase makes every query fail until the test ends.
func closeDatabase(t *testing.T) {
	t.Helper()
	closed, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	open := database.AppDB
	database.AppDB = closed
	t.Cleanup(func() { database.AppDB = open })
}

// A failed query says nothing about the rights of a user. Without a permission the user
// gives up, so only a foreign or a missing record may answer 403 or 404.
func TestFailedOwnerCheckIsAServerError(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `
		INSERT INTO warming_scripts (id, title, category, created_by) VALUES (901, 's', 'c', 2);
		INSERT INTO warming_templates (id, category, name, created_by, structure) VALUES (901, 'c', 't', 2, '[]');
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, created_by)
			VALUES ('11111111-1111-1111-1111-111111111111', 'r', 'a', 'b', 901, 2);
		INSERT INTO warming_logs (id, room_id, sender_instance_id, receiver_instance_id, message_content, status)
			VALUES (901, '11111111-1111-1111-1111-111111111111', 'a', 'b', 'm', 'SUCCESS')`)
	calls := map[string]recordCall{
		"script lines": {GetAllWarmingScriptLines, "scriptId", "901"},
		"room":         {GetWarmingRoomByID, "id", "11111111-1111-1111-1111-111111111111"},
		"log":          {GetWarmingLogByID, "id", "901"},
		"template":     {DeleteWarmingTemplate, "id", "901"},
		"script":       {DeleteWarmingScript, "id", "901"},
	}
	for name, call := range calls {
		if status := call.statusFor(t, 3); status != http.StatusForbidden {
			t.Errorf("%s of another user: status = %d, want 403", name, status)
		}
	}
	if status := (recordCall{GetAllWarmingScriptLines, "scriptId", "999"}).statusFor(t, 2); status != http.StatusNotFound {
		t.Errorf("lines of a missing script: status = %d, want 404", status)
	}

	closeDatabase(t)
	for name, call := range calls {
		if status := call.statusFor(t, 2); status != http.StatusInternalServerError {
			t.Errorf("%s without a database: status = %d, want 500", name, status)
		}
	}
}
