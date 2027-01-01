package service

import (
	"strings"
	"testing"

	"charon/internal/model"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// The sender chooses the push name. A line break in it must not start a log line that
// looks like a message of the system.
func TestPushNameCannotForgeALogLine(t *testing.T) {
	sessionsLock.Lock()
	sessions["named"] = &model.Session{Client: &whatsmeow.Client{Store: &store.Device{LIDs: knownLIDs{}}}}
	sessionsLock.Unlock()
	t.Cleanup(func() {
		sessionsLock.Lock()
		defer sessionsLock.Unlock()
		delete(sessions, "named")
	})
	logged := captureLog(t)
	message := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Sender: types.NewJID("555000999", types.HiddenUserServer)},
			PushName:      "name\nFORGED",
		},
		Message: &waE2E.Message{Conversation: proto.String("hi")},
	}
	resolveSenderNumber("named", message)
	if !strings.Contains(logged.String(), "nameFORGED") {
		t.Errorf("log = %q, want the name on one line", logged)
	}
}
