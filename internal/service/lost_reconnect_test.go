package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Accounts that reconnect together wait some seconds before they count as online. An
// account that loses its connection again in that time must stay disconnected.
func TestConnectionLostDuringTheActivationDelay(t *testing.T) {
	db := dbtest.UseSchema(t)
	session := seedOnlineAccount(t, "a")
	jid := types.NewJID("919000000000", types.DefaultUserServer)
	session.Client.Store.ID = &jid
	lastReconnectLock.Lock()
	previous := lastReconnectTime
	lastReconnectTime = time.Now() // another account just came back
	lastReconnectLock.Unlock()
	t.Cleanup(func() {
		lastReconnectLock.Lock()
		lastReconnectTime = previous
		lastReconnectLock.Unlock()
	})

	handle := eventHandler("a")
	handle(&events.Disconnected{})
	activated := make(chan struct{})
	go func() {
		defer close(activated)
		handle(&events.Connected{})
	}()
	time.Sleep(time.Second) // the shortest delay is 3 seconds
	if !stillConnected("a", session) {
		t.Fatal("the account did not reconnect")
	}
	handle(&events.Disconnected{})
	<-activated

	if status, connected := storedStatus(t, db, "a"); status != "disconnected" || connected {
		t.Errorf("stored status = %q, connected = %v, want a lost connection", status, connected)
	}
}
