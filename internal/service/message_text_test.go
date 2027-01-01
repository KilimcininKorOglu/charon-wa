package service

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// A person can write under a picture, a video or a document. The text must reach
// the receivers of the message, whatever it is attached to.
func TestTextOfEveryMessageKindIsRead(t *testing.T) {
	text := "where is my order?"
	document := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: &text}}
	for kind, message := range map[string]*waE2E.Message{
		"plain text":       {Conversation: &text},
		"reply":            {ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text}},
		"image":            {ImageMessage: &waE2E.ImageMessage{Caption: &text}},
		"video":            {VideoMessage: &waE2E.VideoMessage{Caption: &text}},
		"document":         document,
		"wrapped document": {DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: document}},
	} {
		// WhatsApp sends a document with a caption inside a second message, which
		// the library removes before the event.
		event := (&events.Message{RawMessage: message}).UnwrapRaw()
		if got := extractMessageText(event); got != text {
			t.Errorf("%s: text = %q, want %q", kind, got, text)
		}
	}
}
