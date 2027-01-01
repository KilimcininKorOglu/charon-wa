package service

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"charon/config"
	"charon/internal/dbtest"
)

// A room can forbid the script as a replacement for the AI. It must then stay silent
// while the AI is off on the server, as it does when the AI fails, and its owner must
// see the reason.
func TestRoomWithoutFallbackIsSilentWhileTheAIIsOff(t *testing.T) {
	useAI(t, "test-key", func(http.ResponseWriter, *http.Request) { t.Error("the AI was asked") })
	config.AIEnabled = false

	answer(activeRoom(t))

	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE status = 'SUCCESS'`); n != 0 {
		t.Errorf("%d answers were sent, want none", n)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM warming_rooms WHERE status = 'ACTIVE' AND current_sequence = 0`); n != 1 {
		t.Error("the room moved on in its script or ended")
	}
	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE status = 'FAILED' AND error_message LIKE '%AI_ENABLED%'`); n != 1 {
		t.Errorf("%d log entries with the reason, want 1", n)
	}
}

// An AI can fail for a while, or be off on the server. The script replaces its
// answers, but the end of the script must not end the room: the AI answers again
// as soon as it works.
func TestEndOfTheFallbackScriptKeepsAnAIRoomActive(t *testing.T) {
	for name, aiOff := range map[string]bool{"the AI fails": false, "the AI is off": true} {
		t.Run(name, func(t *testing.T) {
			var works atomic.Bool
			useAI(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
				if !works.Load() {
					refuseWithSecret(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"from the AI"}]}}]}`); err != nil {
					t.Errorf("write response: %v", err)
				}
			})
			dbtest.MustExec(t, `UPDATE warming_rooms SET fallback_to_script = true`)
			config.AIEnabled = !aiOff

			for range 4 { // The script has two lines.
				answer(activeRoom(t))
			}
			if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE message_content IN ('one', 'five')`); n != 2 {
				t.Errorf("%d script replies, want each of the 2 lines once", n)
			}

			works.Store(true)
			config.AIEnabled = true
			answer(activeRoom(t))
			if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE message_content = 'from the AI'`); n != 1 {
				t.Errorf("%d answers of the working AI, want 1", n)
			}
		})
	}
}
