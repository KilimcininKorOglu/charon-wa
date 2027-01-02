package warming

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"
	warmingModel "charon/internal/model/warming"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// seedRoomsOfOwners stores one active room between two instances and one active
// auto-reply room for users 1 to 7. Only some of them may use the instances.
func seedRoomsOfOwners(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
			(1, 'admin', '1@example.com', 'x', 'admin', true), (2, 'both', '2@example.com', 'x', 'user', true),
			(3, 'sender only', '3@example.com', 'x', 'user', true), (4, 'none', '4@example.com', 'x', 'user', true),
			(5, 'viewer', '5@example.com', 'x', 'viewer', true), (6, 'inactive', '6@example.com', 'x', 'user', false),
			(7, 'deleted', '7@example.com', 'x', 'user', true);
		INSERT INTO instances (instance_id, status) VALUES ('a', 'online'), ('b', 'online');
		INSERT INTO user_instances (user_id, instance_id) VALUES
			(2, 'a'), (2, 'b'), (3, 'a'), (5, 'a'), (5, 'b'), (6, 'a'), (6, 'b'), (7, 'a'), (7, 'b');
		INSERT INTO warming_scripts (id, title, category, created_by) SELECT id, 's', 'casual', id FROM users;
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, next_run_at, created_by)
			SELECT ('00000000-0000-0000-0000-00000000000' || id)::uuid, username, 'a', 'b', id, 'ACTIVE', 'BOT_VS_BOT', NOW(), id FROM users;
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, whitelisted_number, created_by)
			SELECT ('00000000-0000-0000-0001-00000000000' || id)::uuid, username, 'a', '', id, 'ACTIVE', 'HUMAN_VS_BOT', '90555000000' || id, id FROM users;
		DELETE FROM users WHERE id = 7;`)
}

// roomStates returns the full row of each room of a type, by the room name.
func roomStates(t *testing.T, roomType string) map[string]string {
	t.Helper()
	rows, err := database.AppDB.Query(`SELECT name, warming_rooms::text FROM warming_rooms WHERE room_type = $1`, roomType)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	states := map[string]string{}
	for rows.Next() {
		var name, row string
		if err := rows.Scan(&name, &row); err != nil {
			t.Fatal(err)
		}
		states[name] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return states
}

// A room runs only while its owner is active and may use its instances, as the
// outbox worker does. An admin may use every instance, a viewer none.
func TestRoomRunsOnlyWithTheAccessOfItsOwner(t *testing.T) {
	seedRoomsOfOwners(t)

	rooms, err := warmingModel.GetActiveRoomsForWorker(100)
	if err != nil {
		t.Fatal(err)
	}
	var running []string
	for _, room := range rooms {
		running = append(running, room.Name)
	}
	slices.Sort(running)
	if want := []string{"admin", "both"}; !slices.Equal(running, want) {
		t.Errorf("the worker runs the rooms of %v, want %v", running, want)
	}

	var answering []string
	for id := 1; id <= 7; id++ {
		room, err := warmingModel.GetActiveHumanRoom("a", fmt.Sprintf("90555000000%d", id))
		if err != nil {
			t.Fatal(err)
		}
		if room != nil {
			answering = append(answering, room.Name)
		}
	}
	// The receiver of an auto-reply room is a person, so one instance is enough.
	if want := []string{"admin", "both", "sender only"}; !slices.Equal(answering, want) {
		t.Errorf("the rooms of %v answer, want %v", answering, want)
	}
}

// roomCall runs a handler for a room and returns the response.
func roomCall(t *testing.T, call echo.HandlerFunc, userID int64, role, roomID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(roomID)
	c.Set("user_id", userID)
	c.Set("role", role)
	if err := call(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatalf("handler: %v", err)
	}
	return rec
}

// A user who lost the access must not start the room again or change whom it
// writes to. An admin cannot start it either, because it runs for its owner.
func TestRoomWithoutAccessCannotBeStartedOrChanged(t *testing.T) {
	seedRoomsOfOwners(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET status = 'PAUSED'`)
	before := roomStates(t, "HUMAN_VS_BOT")
	const room = "00000000-0000-0000-0001-000000000004"
	calls := map[string]struct {
		handler echo.HandlerFunc
		body    string
	}{
		"start":   {UpdateRoomStatus, `{"status":"ACTIVE"}`},
		"restart": {RestartWarmingRoom, ""},
		"update":  {UpdateWarmingRoom, `{"name":"new","scriptId":4,"whitelistedNumber":"+905550000099"}`},
		"create":  {CreateWarmingRoom, `{"name":"new","senderInstanceId":"a","scriptId":4,"roomType":"HUMAN_VS_BOT","whitelistedNumber":"+905550000099"}`},
	}
	for name, call := range calls {
		if rec := roomCall(t, call.handler, 4, "user", room, call.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s, want 403", name, rec.Code, rec.Body)
		}
	}
	if rec := roomCall(t, UpdateRoomStatus, 1, "admin", room, `{"status":"ACTIVE"}`); rec.Code != http.StatusForbidden {
		t.Errorf("start by an admin: %d %s, want 403", rec.Code, rec.Body)
	}
	if after := roomStates(t, "HUMAN_VS_BOT"); !maps.Equal(after, before) {
		t.Errorf("a refused request changed a room:\n%v\nwant\n%v", after, before)
	}

	// Stopping stays possible, and so does everything with the access.
	if rec := roomCall(t, UpdateRoomStatus, 4, "user", room, `{"status":"STOPPED"}`); rec.Code != http.StatusOK {
		t.Errorf("stop: %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := roomCall(t, UpdateRoomStatus, 3, "user", "00000000-0000-0000-0001-000000000003", `{"status":"ACTIVE"}`); rec.Code != http.StatusOK {
		t.Errorf("start with access: %d %s, want 200", rec.Code, rec.Body)
	}
}

// adminChange runs an admin handler for a user.
func adminChange(t *testing.T, call echo.HandlerFunc, userID, body string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id", "instanceId")
	c.SetParamValues(userID, "a")
	c.Set("user_claims", &service.Claims{UserID: 1, Role: "admin"})
	if err := call(c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("admin change: %d %s (%v), want 200", rec.Code, rec.Body, err)
	}
}

// When an admin takes the access away, the rooms of that user pause at once and
// the rooms of others keep running.
func TestLosingAccessPausesTheRoomsOfTheUser(t *testing.T) {
	for name, change := range map[string]func(t *testing.T){
		"revoke":     func(t *testing.T) { adminChange(t, handler.RevokeInstance, "2", "") },
		"viewer":     func(t *testing.T) { adminChange(t, handler.UpdateUser, "2", `{"role":"viewer"}`) },
		"deactivate": func(t *testing.T) { adminChange(t, handler.UpdateUser, "2", `{"is_active":false}`) },
		"delete":     func(t *testing.T) { adminChange(t, handler.DeleteUser, "2", "") },
	} {
		t.Run(name, func(t *testing.T) {
			seedRoomsOfOwners(t)
			change(t)
			var ofUser, ofAdmin int
			if err := database.AppDB.QueryRow(`SELECT COUNT(*) FILTER (WHERE name = 'both' AND status = 'PAUSED'),
				COUNT(*) FILTER (WHERE name = 'admin' AND status = 'ACTIVE') FROM warming_rooms`).Scan(&ofUser, &ofAdmin); err != nil {
				t.Fatal(err)
			}
			if ofUser != 2 || ofAdmin != 2 {
				t.Errorf("%d rooms of the user are paused and %d of the admin run, want 2 and 2", ofUser, ofAdmin)
			}
		})
	}
}
