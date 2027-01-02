package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/config"
	"charon/database"
	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"
)

// useAI makes the seeded room answer with an AI behind the given handler.
func useAI(t *testing.T, key string, handler http.HandlerFunc) {
	t.Helper()
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_enabled = true, fallback_to_script = false`)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", server.URL)
	previousKey, previousAI, previousLimit := config.GeminiAPIKey, config.AIEnabled, config.AIConversationHistoryLimit
	config.GeminiAPIKey, config.AIEnabled, config.AIConversationHistoryLimit = key, true, 10
	t.Cleanup(func() {
		config.GeminiAPIKey, config.AIEnabled, config.AIConversationHistoryLimit = previousKey, previousAI, previousLimit
	})
}

func refuseWithSecret(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, `{"error":{"code":404,"message":"secret detail","status":"NOT_FOUND"}}`, http.StatusNotFound)
}

// The owner of a room cannot read the server log. The warming log must show that
// the AI failed and why, without the text that the remote server sent.
func TestFailedAIReplyIsInTheLogOfTheRoom(t *testing.T) {
	for name, tc := range map[string]struct {
		key, reason string
		fallback    bool
		replies     int
	}{
		"refused":               {"test-key", "404", false, 0},
		"no key":                {"", "GEMINI_API_KEY", false, 0},
		"refused with fallback": {"test-key", "404", true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			useAI(t, tc.key, refuseWithSecret)
			if tc.fallback {
				dbtest.MustExec(t, `UPDATE warming_rooms SET fallback_to_script = true`)
			}

			answer(activeRoom(t))

			var reason, sender string
			if err := database.AppDB.QueryRow(`SELECT error_message, sender_instance_id FROM warming_logs WHERE status = 'FAILED'`).Scan(&reason, &sender); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(reason, tc.reason) || strings.Contains(reason, "secret") || sender != "of-7" {
				t.Errorf("failed entry of %s: %q, want %q and no remote text", sender, reason, tc.reason)
			}
			if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE status = 'SUCCESS' AND message_content = 'one'`); n != tc.replies {
				t.Errorf("%d script replies, want %d", n, tc.replies)
			}
		})
	}
}

// The AI gets the conversation with the person of the room. A message that never
// reached them is no part of it, and neither are the messages of a person whose
// number the room had before.
func TestAIReadsOnlyTheConversationWithThePerson(t *testing.T) {
	const earlier = "905550000001"
	var body string
	useAI(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		body = string(data)
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	})
	room := activeRoom(t)
	for _, entry := range []struct{ from, to, text, status, sender string }{
		{earlier, "of-7", "earlier person asks", "SUCCESS", "human"},
		{"of-7", earlier, "earlier person is answered", "SUCCESS", "bot"},
		{roomSender, "of-7", "first question", "SUCCESS", "human"},
		{"of-7", roomSender, "first answer", "SUCCESS", "bot"},
		{"of-7", roomSender, "undelivered answer", "FAILED", "bot"},
		{roomSender, "of-7", "second question", "SUCCESS", "human"},
	} {
		if err := warmingModel.CreateWarmingLog(room.ID, 0, entry.from, entry.to, entry.text, entry.status, "", entry.sender, 7); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := getAIReply(room); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{
		"first question": true, "first answer": true, "second question": true, "undelivered": false, "earlier person": false,
	} {
		if strings.Contains(body, text) != want {
			t.Errorf("the AI got %q = %v, want %v: %s", text, !want, want, body)
		}
	}
}
