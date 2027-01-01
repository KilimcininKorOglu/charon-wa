package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"

	"go.mau.fi/whatsmeow/types/events"
)

// The Instances page loads its list again only after this event. Without it an account
// that lost its connection stays "connected" there. Each loss is one event.
func TestLostConnectionIsAnnouncedOnce(t *testing.T) {
	for name, event := range map[string]any{
		"lost": &events.Disconnected{}, "replaced": &events.StreamReplaced{},
	} {
		t.Run(name, func(t *testing.T) {
			dbtest.UseSchema(t)
			conn := listenSocket(t, "a")
			seedOnlineAccount(t, "a")
			eventHandler("a")(event)
			if status := announcedStatus(t, conn); status != "disconnected" {
				t.Errorf("announced status = %q, want disconnected", status)
			}
			if err := conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if _, message, err := conn.ReadMessage(); err == nil {
				t.Errorf("a second event: %s", message)
			}
		})
	}
}
