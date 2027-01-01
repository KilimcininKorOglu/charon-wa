package service

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"charon/config"
	"charon/internal/dbtest"
)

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
