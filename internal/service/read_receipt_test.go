package service

import (
	"strings"
	"testing"
	"time"

	"charon/config"
	"charon/internal/dbtest"
	"charon/internal/model"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// whatsmeow handles the events of an account one after another. The pause before a
// read receipt must not hold back the messages of other people.
func TestReadReceiptDoesNotHoldBackOtherMessages(t *testing.T) {
	dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET send_real_message = true`)
	lastReplyTime.Store(activeRoom(t).ID.String(), time.Now()) // no answer, only the receipt
	previousCooldown := config.WarmingAutoReplyCooldown
	config.WarmingAutoReplyCooldown = 3600
	sessionsLock.Lock()
	sessions["of-7"] = &model.Session{Client: &whatsmeow.Client{Store: &store.Device{}}}
	sessionsLock.Unlock()
	logged := captureLog(t)
	t.Cleanup(func() {
		config.WarmingAutoReplyCooldown = previousCooldown
		sessionsLock.Lock()
		defer sessionsLock.Unlock()
		delete(sessions, "of-7")
	})

	started := time.Now()
	if err := HandleIncomingMessage("of-7", roomSender, "hi", types.NewJID(roomSender, types.DefaultUserServer), "m", "a.b.c@x"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("the next message waits %v", took)
	}
	time.Sleep(3500 * time.Millisecond)
	if !strings.Contains(logged.String(), "sender JID") {
		t.Error("no read receipt was tried")
	}
}
