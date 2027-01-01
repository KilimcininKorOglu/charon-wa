package service

import (
	"strings"
	"testing"

	"charon/config"
	"charon/internal/model"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// WhatsApp can hide the number of a person. The room then holds the hidden ID,
// and the answer must go to the chat of that ID. With the server of the phone
// numbers it would go to nobody, or to a stranger with that number.
func TestReplyGoesToTheChatOfAHiddenID(t *testing.T) {
	for name, tc := range map[string]struct {
		sender string
		chat   types.JID
		want   string
	}{
		"phone number":               {roomSender, types.NewJID(roomSender, types.DefaultUserServer), roomSender + "@s.whatsapp.net"},
		"hidden ID, known number":    {roomSender, types.NewJID("111", types.HiddenUserServer), roomSender + "@s.whatsapp.net"},
		"hidden ID, unknown number":  {"222", types.NewJID("222", types.HiddenUserServer), "222@lid"},
		"hidden ID with a device ID": {"222", types.JID{User: "222", Device: 3, Server: types.HiddenUserServer}, "222@lid"},
	} {
		if got := replyAddress(tc.sender, tc.chat).String(); got != tc.want {
			t.Errorf("%s: address = %s, want %s", name, got, tc.want)
		}
	}
}

// WhatsApp knows no phone number with the digits of a hidden ID, so the check of
// the number would refuse every answer. This client has no connection, so the
// error names the step that the message reached.
func TestHiddenIDIsNotCheckedAsANumber(t *testing.T) {
	previousMin, previousMax := config.TypingDelayMin, config.TypingDelayMax
	config.TypingDelayMin, config.TypingDelayMax = 1, 1
	t.Cleanup(func() { config.TypingDelayMin, config.TypingDelayMax = previousMin, previousMax })
	session := &model.Session{Client: whatsmeow.NewClient(&store.Device{}, nil)}
	for server, step := range map[string]string{
		types.HiddenUserServer: "failed to send message:", types.DefaultUserServer: "failed to verify receiver number:",
	} {
		sent, reason := sendWarmingMessageInternal(session, types.NewJID("222", server), "hi", 0)
		if sent || !strings.HasPrefix(reason, step) {
			t.Errorf("%s: sent = %v, reason = %q, want %q", server, sent, reason, step)
		}
	}
}
