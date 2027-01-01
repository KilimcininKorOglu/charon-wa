package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// receive passes a message of the person of the room to the event handler.
func receive(chat types.JID, message *waE2E.Message) {
	handleMessageEvent("of-7", &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat: chat, Sender: types.NewJID(roomSender, types.DefaultUserServer), IsGroup: chat.Server == types.GroupServer,
			},
			ID: "m", Timestamp: time.Now(),
		},
		Message: message,
	})
}

// The auto-reply is for what the person writes to the account. A message to a
// group, a status post, a reaction, an edit or a deletion is not meant for it.
func TestAutoReplyIgnoresWhatIsNotWrittenToTheAccount(t *testing.T) {
	dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	person := types.NewJID(roomSender, types.DefaultUserServer)
	text := &waE2E.Message{Conversation: new("hi")}
	edit := &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), EditedMessage: text}
	for name, event := range map[string]struct {
		chat    types.JID
		message *waE2E.Message
	}{
		"group":          {types.NewJID("120363000000000000", types.GroupServer), text},
		"status":         {types.StatusBroadcastJID, text},
		"broadcast list": {types.NewJID("1600000000", types.BroadcastServer), text},
		"channel":        {types.NewJID("120363000000000001", types.NewsletterServer), text},
		"reaction":       {person, &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: new("+")}}},
		"deletion":       {person, &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum()}}},
		"edit":           {person, &waE2E.Message{ProtocolMessage: edit}},
		"vote":           {person, &waE2E.Message{PollUpdateMessage: &waE2E.PollUpdateMessage{}}},
		"empty":          {person, &waE2E.Message{}},
	} {
		receive(event.chat, event.message)
		// The entry of the person is stored before the handler returns.
		if n := countRows(t, `SELECT COUNT(*) FROM warming_logs`); n != 0 {
			t.Errorf("%s: %d log entries, want none", name, n)
			dbtest.MustExec(t, `DELETE FROM warming_logs`)
		}
	}
}

// A picture without a text is a message too, and WhatsApp can hide the number of
// a direct chat.
func TestAutoReplyAnswersDirectMessages(t *testing.T) {
	for name, event := range map[string]struct {
		chat    types.JID
		message *waE2E.Message
	}{
		"text":                 {types.NewJID(roomSender, types.DefaultUserServer), &waE2E.Message{Conversation: new("hi")}},
		"picture without text": {types.NewJID(roomSender, types.DefaultUserServer), &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}},
		"chat with hidden ID":  {types.NewJID("111", types.HiddenUserServer), &waE2E.Message{Conversation: new("hi")}},
	} {
		t.Run(name, func(t *testing.T) {
			db := dbtest.UseSchema(t)
			enableAutoReply(t)
			seedHumanRoom(t)
			receive(event.chat, event.message)
			waitForLog(t, db, "one")
		})
	}
}
