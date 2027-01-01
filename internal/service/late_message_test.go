package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// WhatsApp keeps the messages for an account that is offline and delivers them
// after the reconnect. The receivers get each one with its original time. The
// auto-reply does not answer a message that is hours old.
func TestMessageFromOfflineTimeIsDeliveredButNotAnswered(t *testing.T) {
	db := dbtest.UseSchema(t)
	enableAutoReply(t)
	seedHumanRoom(t)
	conn := listenSocket(t, "of-7")
	sent := time.Now().Add(-3 * time.Hour)
	person := types.NewJID("919000000000", types.DefaultUserServer)

	handleMessageEvent("of-7", &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: person, Sender: person},
			ID:            "late", Timestamp: sent,
		},
		Message: &waE2E.Message{Conversation: new("sent while offline")},
	})

	var event struct {
		Data struct {
			MessageID string `json:"message_id"`
			Message   string `json:"message"`
			Timestamp int64  `json:"timestamp"`
		} `json:"data"`
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("the message was not delivered: %v", err)
	}
	if got := event.Data; got.MessageID != "late" || got.Message != "sent while offline" || got.Timestamp != sent.Unix() {
		t.Errorf("delivered %+v, want the message with its original time %d", got, sent.Unix())
	}

	// The entry of the person is stored before the handler returns, and an answer
	// needs that step.
	var entries int
	if err := db.QueryRow(`SELECT COUNT(*) FROM warming_logs`).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if entries != 0 {
		t.Errorf("the auto-reply took the old message: %d log entries", entries)
	}
}
