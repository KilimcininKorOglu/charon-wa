package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"

	"go.mau.fi/whatsmeow/types"
)

// A client that listens to the instance of the room gets both sides of the talk. The
// writer of the first message is a person, whose number is no instance.
func TestBothSidesOfAnAutoReplyRoomAreLive(t *testing.T) {
	dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	socket := listenSocket(t, "of-7")

	if err := HandleIncomingMessage("of-7", roomSender, "hi", types.JID{}, "m", "s"); err != nil {
		t.Fatal(err)
	}
	if err := socket.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hi", "one"} {
		var event struct {
			Event string `json:"event"`
			Data  struct {
				Message string `json:"message"`
			} `json:"data"`
		}
		if err := socket.ReadJSON(&event); err != nil {
			t.Fatalf("no event for %q: %v", want, err)
		}
		if event.Data.Message != want {
			t.Errorf("event %s holds %q, want %q", event.Event, event.Data.Message, want)
		}
	}
}
