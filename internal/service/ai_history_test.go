package service

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"charon/internal/dbtest"
)

// The AI must build only on messages that the person knows. An answer that failed, or
// that an earlier dry run simulated, never reached them. While the room simulates, its
// own answers belong to the talk.
func TestAIHistoryHoldsOnlyWhatThePersonKnows(t *testing.T) {
	var request string
	useAI(t, "key", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		request = string(body)
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	})
	dbtest.MustExec(t, `INSERT INTO warming_logs (room_id, sender_instance_id, receiver_instance_id, message_content, status, error_message, sender_type, executed_at)
		SELECT r.id, l.sender, l.receiver, l.message, l.status, l.error, l.type, NOW() - l.age * INTERVAL '1 second'
		FROM warming_rooms r, (VALUES
			('919000000000', 'of-7', 'question-1', 'SUCCESS', '', 'human', 9),
			('of-7', '919000000000', 'simulated', 'SUCCESS', 'dry-run mode', 'bot', 8),
			('of-7', '919000000000', 'failed', 'FAILED', 'offline', 'bot', 7),
			('of-7', '919000000000', 'received', 'SUCCESS', '', 'bot', 6),
			('919000000000', 'of-7', 'question-2', 'SUCCESS', '', 'human', 5)) AS l(sender, receiver, message, status, error, type, age)`)

	for _, tc := range []struct {
		real bool
		want map[string]bool
	}{
		{true, map[string]bool{"question-1": true, "simulated": false, "failed": false, "received": true, "question-2": true}},
		{false, map[string]bool{"question-1": true, "simulated": true, "failed": false, "received": true, "question-2": true}},
	} {
		room := activeRoom(t)
		room.SendRealMessage = tc.real
		if _, err := getAIReply(room); err != nil {
			t.Fatal(err)
		}
		for message, want := range tc.want {
			if got := strings.Contains(request, message); got != want {
				t.Errorf("real messages %v: history holds %q = %v, want %v", tc.real, message, got, want)
			}
		}
	}
}
