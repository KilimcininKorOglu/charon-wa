package service

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charon/config"
	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"

	"go.mau.fi/whatsmeow/types"
)

// seedHumanRoom stores a user, an instance and an active dry-run room that
// answers 905550000000 from that instance with lines 1 and 5 of a script.
func seedHumanRoom(t *testing.T) {
	t.Helper()
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id) VALUES ('of-7'), ('of-8');
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'of-7');
		INSERT INTO warming_scripts (id, title, created_by) VALUES (1, 's', 7);
		INSERT INTO warming_script_lines (script_id, sequence_order, actor_role, message_content)
			VALUES (1, 1, 'ACTOR_A', 'one'), (1, 5, 'ACTOR_A', 'five');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, status,
			send_real_message, room_type, whitelisted_number, reply_delay_min, reply_delay_max, created_by)
			VALUES ('r', 'of-7', '', 1, 'ACTIVE', false, 'HUMAN_VS_BOT', '905550000000', 0, 0, 7);`)
}

// enableAutoReply turns the auto-reply on until the test ends.
func enableAutoReply(t *testing.T) {
	t.Helper()
	previous := config.WarmingAutoReplyEnabled
	config.WarmingAutoReplyEnabled = true
	t.Cleanup(func() { config.WarmingAutoReplyEnabled = previous })
}

// A person can write to the instances of two users. The room of one user must
// not store or answer a message that arrived at the instance of the other.
func TestAutoReplyIgnoresMessagesToOtherInstances(t *testing.T) {
	db := dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)

	for _, instance := range []string{"of-8", "of-7"} {
		if err := HandleIncomingMessage(instance, "905550000000", "to "+instance, types.JID{}, "m", "s"); err != nil {
			t.Fatalf("message to %s: %v", instance, err)
		}
	}
	waitForLog(t, db, "one")

	var foreign int
	if err := db.QueryRow(`SELECT COUNT(*) FROM warming_logs
		WHERE message_content = 'to of-8' OR sender_instance_id = 'of-8'`).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if foreign != 0 {
		t.Errorf("the room holds %d entries of the other instance, want 0", foreign)
	}
}

// Each script line answers one message, also when the order of the lines has a
// gap. The message after the last line finishes the room.
func TestAutoReplySendsEachLineOnceAndFinishes(t *testing.T) {
	db := dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	message := func() {
		t.Helper()
		if err := HandleIncomingMessage("of-7", "905550000000", "hi", types.JID{}, "m", "s"); err != nil {
			t.Fatal(err)
		}
	}

	message()
	waitForLog(t, db, "one")
	message()
	waitForLog(t, db, "five")
	message()
	waitForRow(t, db, `SELECT COUNT(*) FROM warming_rooms WHERE status = 'FINISHED'`)

	var replies int
	if err := db.QueryRow(`SELECT COUNT(*) FROM warming_logs WHERE message_content IN ('one', 'five')`).Scan(&replies); err != nil {
		t.Fatal(err)
	}
	if replies != 2 {
		t.Errorf("%d replies, want each of the 2 lines once", replies)
	}
}

// The user chooses the model of a room, and each model has its own price. A room
// without one uses GEMINI_DEFAULT_MODEL.
func TestAIReplyUsesTheModelOfTheRoom(t *testing.T) {
	dbtest.UseSchema(t)
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", server.URL)
	previousKey, previousModel := config.GeminiAPIKey, config.GeminiDefaultModel
	config.GeminiAPIKey, config.GeminiDefaultModel = "test-key", "default-model"
	t.Cleanup(func() { config.GeminiAPIKey, config.GeminiDefaultModel = previousKey, previousModel })

	for model, want := range map[string]string{
		"room-model": "/models/room-model:", "models/room-model": "/models/room-model:", "": "/models/default-model:",
	} {
		if _, err := getAIReply(&warmingModel.WarmingRoom{AIModel: model}); err != nil {
			t.Fatalf("model %q: %v", model, err)
		}
		if !strings.Contains(path, want) {
			t.Errorf("model %q: request to %s, want %s", model, path, want)
		}
	}
}

// waitForLog waits until the background reply with the given text is stored.
func waitForLog(t *testing.T, db *sql.DB, text string) {
	t.Helper()
	waitForRow(t, db, `SELECT COUNT(*) FROM warming_logs WHERE message_content = $1`, text)
}

// waitForRow waits until a background reply makes the count query positive.
func waitForRow(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	for range 200 {
		var count int
		if err := db.QueryRow(query, args...).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no row for %s %v", query, args)
}
