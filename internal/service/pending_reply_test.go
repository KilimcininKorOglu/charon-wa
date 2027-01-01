package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/config"
	"charon/database"
	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"

	"go.mau.fi/whatsmeow/types"
)

const roomSender = "919000000000"

// answer runs the delayed part of an answer to the person of the seeded room.
func answer(room *warmingModel.WarmingRoom) {
	processAutoReply(room, "of-7", roomSender, types.NewJID(roomSender, types.DefaultUserServer))
}

// activeRoom returns the seeded room as a message that just arrived found it.
func activeRoom(t *testing.T) *warmingModel.WarmingRoom {
	t.Helper()
	room, err := warmingModel.GetActiveHumanRoom("of-7", roomSender)
	if err != nil || room == nil {
		t.Fatalf("room = %v (%v)", room, err)
	}
	return room
}

func countRows(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := database.AppDB.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The owner stops a room because it must not write any more. An answer that was
// already waiting for its delay must not go out either, nor use up a line.
func TestChangedRoomSendsNoPendingReply(t *testing.T) {
	for name, change := range map[string]string{
		"paused":         `UPDATE warming_rooms SET status = 'PAUSED'`,
		"stopped":        `UPDATE warming_rooms SET status = 'STOPPED'`,
		"deleted":        `DELETE FROM warming_rooms`,
		"other number":   `UPDATE warming_rooms SET whitelisted_number = '919000000001'`,
		"access removed": `DELETE FROM user_instances`,
	} {
		t.Run(name, func(t *testing.T) {
			dbtest.UseSchema(t)
			seedHumanRoom(t)
			room := activeRoom(t)
			dbtest.MustExec(t, change)

			answer(room)

			if n := countRows(t, `SELECT COUNT(*) FROM warming_logs`); n != 0 {
				t.Errorf("%d replies after the change, want none", n)
			}
			if n := countRows(t, `SELECT COUNT(*) FROM warming_rooms WHERE current_sequence <> 0`); n != 0 {
				t.Error("the reply used up a script line")
			}
		})
	}
}

// A change to dry-run during the delay holds for the waiting answer. The account
// has no connection here, so a real send would be logged as failed.
func TestPendingReplyFollowsTheChangeToDryRun(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET send_real_message = true`)
	room := activeRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET send_real_message = false`)

	answer(room)

	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE status = 'SUCCESS' AND error_message = 'dry-run mode'`); n != 1 {
		t.Errorf("%d dry-run replies, want 1", n)
	}
}

// The AI can need many seconds, and the owner can stop the room in that time.
func TestRoomStoppedWhileTheAIWritesSendsNothing(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_enabled = true`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dbtest.MustExec(t, `UPDATE warming_rooms SET status = 'STOPPED'`)
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", server.URL)
	previousKey, previousAI := config.GeminiAPIKey, config.AIEnabled
	config.GeminiAPIKey, config.AIEnabled = "test-key", true
	t.Cleanup(func() { config.GeminiAPIKey, config.AIEnabled = previousKey, previousAI })

	answer(activeRoom(t))

	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs`); n != 0 {
		t.Errorf("%d replies after the stop, want none", n)
	}
}

// The end of the script must not replace the status that the owner has set.
func TestFinishKeepsTheStatusOfAPausedRoom(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	room := activeRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET status = 'PAUSED'`)

	if err := warmingModel.FinishRoom(room.ID); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM warming_rooms WHERE status = 'PAUSED'`); n != 1 {
		t.Error("the paused room is finished")
	}
}
