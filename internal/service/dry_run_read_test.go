package service

import (
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/model"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// A dry run is only a simulation. The contact must not see a message as read that
// nobody read.
func TestDryRunRoomMarksNothingAsRead(t *testing.T) {
	db := dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	sessionsLock.Lock()
	sessions["of-7"] = &model.Session{Client: &whatsmeow.Client{Store: &store.Device{}}}
	sessionsLock.Unlock()
	t.Cleanup(func() {
		sessionsLock.Lock()
		defer sessionsLock.Unlock()
		delete(sessions, "of-7")
	})
	logged := captureLog(t)

	// The sender has no valid address, so an attempt to send a receipt ends in the log.
	if err := HandleIncomingMessage("of-7", roomSender, "hi", types.NewJID(roomSender, types.DefaultUserServer), "m", "a.b.c@x"); err != nil {
		t.Fatal(err)
	}
	attempted := strings.Contains(logged.String(), "sender JID")
	waitForLog(t, db, "one")
	if attempted {
		t.Error("the dry run tried to mark the message as read")
	}
}
