package warming

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/handler"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// readAs calls a list handler as the user and returns the body.
func readAs(t *testing.T, list echo.HandlerFunc, userID int64, role string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	c.Set("user_id", userID)
	c.Set("role", role)
	if err := list(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("list as user %d: %d %s", userID, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// deleteUserTwo deletes user 2 as admin 1.
func deleteUserTwo(t *testing.T) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodDelete, "/", nil), rec)
	c.SetParamNames("id")
	c.SetParamValues("2")
	c.Set("user_claims", &service.Claims{UserID: 1, Username: "admin", Role: "admin"})
	if err := handler.DeleteUser(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
}

// requirePrivate checks who sees the private and the shared record of a list.
func requirePrivate(t *testing.T, name string, list echo.HandlerFunc) {
	t.Helper()
	for id, role := range map[int64]string{3: "user", 4: "viewer"} {
		body := readAs(t, list, id, role)
		if strings.Contains(body, "private-record") {
			t.Errorf("%s: a %s sees the record of the deleted user: %s", name, role, body)
		}
		if name != "rooms" && !strings.Contains(body, "shared-record") {
			t.Errorf("%s: a %s does not see the shared record: %s", name, role, body)
		}
	}
	if body := readAs(t, list, 1, "admin"); !strings.Contains(body, "private-record") {
		t.Errorf("%s: the admin does not see the record: %s", name, body)
	}
}

// The rooms, scripts and templates of a user are private. They stay private when
// an admin deletes the user, and the admin can still manage them. The records
// that Charon installs have no owner and stay shared.
func TestRecordsOfADeletedUserStayPrivate(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES
			(1, 'admin', '1@example.com', 'x', 'admin'), (2, 'gone', '2@example.com', 'x', 'user'),
			(3, 'other', '3@example.com', 'x', 'user'), (4, 'viewer', '4@example.com', 'x', 'viewer');
		INSERT INTO instances (instance_id) VALUES ('a');
		INSERT INTO warming_scripts (id, title, category, created_by) VALUES (900, 'private-record', 'c', 2), (901, 'shared-record', 'c', NULL);
		INSERT INTO warming_templates (category, name, created_by, structure) VALUES ('c', 'private-record', 2, '[]'), ('c', 'shared-record', NULL, '[]');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, room_type, whitelisted_number, created_by)
			VALUES ('private-record', 'a', '', 900, 'HUMAN_VS_BOT', '905550000000', 2);`)
	deleteUserTwo(t)

	requirePrivate(t, "rooms", GetAllWarmingRooms)
	requirePrivate(t, "scripts", GetAllWarmingScripts)
	requirePrivate(t, "templates", GetAllWarmingTemplates)
}
