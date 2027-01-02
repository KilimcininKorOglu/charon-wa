package service

import (
	"bytes"
	"context"
	"testing"
	"time"

	"charon/internal/model"

	"github.com/gorilla/websocket"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"go.mau.fi/whatsmeow/util/gcmutil"
	"go.mau.fi/whatsmeow/util/hkdfutil"
	"google.golang.org/protobuf/proto"
)

var editor = types.NewJID("905550000000", types.DefaultUserServer)

// messageKey is the secret that WhatsApp sends with a message for later edits.
var messageKey = bytes.Repeat([]byte{7}, 32)

// oneSecret knows the key of the message "original" only.
type oneSecret struct{ store.MsgSecretStore }

func (oneSecret) GetMessageSecret(_ context.Context, _, sender types.JID, id types.MessageID) ([]byte, types.JID, error) {
	if id != "original" {
		return nil, types.EmptyJID, nil
	}
	return messageKey, sender, nil
}

func editOf(id string, content *waE2E.Message) *waE2E.Message {
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), Key: &waCommon.MessageKey{ID: &id}, EditedMessage: content,
	}}
}

// encryptedEditOf builds the second form of an edit, as WhatsApp encrypts it.
func encryptedEditOf(t *testing.T, id string, content *waE2E.Message) *waE2E.Message {
	t.Helper()
	plain, err := proto.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	info := id + editor.String() + editor.String() + string(whatsmeow.EncSecretMessageEdit)
	iv := bytes.Repeat([]byte{1}, 12)
	payload, err := gcmutil.Encrypt(hkdfutil.SHA256(messageKey, nil, []byte(info), 32), iv, plain, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &waE2E.Message{SecretEncryptedMessage: &waE2E.SecretEncryptedMessage{
		SecretEncType:    waE2E.SecretEncryptedMessage_MESSAGE_EDIT.Enum(),
		TargetMessageKey: &waCommon.MessageKey{ID: &id, RemoteJID: new(editor.String())},
		EncPayload:       payload, EncIV: iv,
	}}
}

// deliver passes a message to the event handler and returns what a receiver gets.
func deliver(t *testing.T, conn *websocket.Conn, message *waE2E.Message) map[string]any {
	t.Helper()
	event := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: editor, Sender: editor}, ID: "event", Timestamp: time.Now(),
		},
		RawMessage: message,
	}
	handleMessageEvent("instance-a", event.UnwrapRaw())
	var got struct {
		Data map[string]any `json:"data"`
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&got); err != nil {
		t.Fatalf("read event: %v", err)
	}
	return got.Data
}

// A receiver must learn the corrected text and which message it replaces, in every
// form in which WhatsApp delivers an edit.
func TestEditedMessageCarriesTheNewTextAndTheOriginalID(t *testing.T) {
	conn := listenSocket(t, "instance-a")
	sessionsLock.Lock()
	sessions["instance-a"] = &model.Session{Client: &whatsmeow.Client{Store: &store.Device{MsgSecrets: oneSecret{}}}}
	sessionsLock.Unlock()
	t.Cleanup(func() {
		sessionsLock.Lock()
		defer sessionsLock.Unlock()
		delete(sessions, "instance-a")
	})
	text := &waE2E.Message{Conversation: new("two boxes")}
	document := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: new("two boxes")}}

	for name, tc := range map[string]struct {
		message  *waE2E.Message
		text, id any
	}{
		"edit":                   {editOf("original", text), "two boxes", "original"},
		"wrapped edit":           {&waE2E.Message{EditedMessage: &waE2E.FutureProofMessage{Message: editOf("original", text)}}, "two boxes", "original"},
		"caption of a document":  {editOf("original", &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: document}}), "two boxes", "original"},
		"encrypted text":         {encryptedEditOf(t, "original", text), "two boxes", "original"},
		"encrypted edit":         {encryptedEditOf(t, "original", editOf("original", text)), "two boxes", "original"},
		"encrypted, unknown key": {encryptedEditOf(t, "unknown", text), "", "unknown"},
		"first message":          {text, "two boxes", nil},
		"deletion":               {&waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum(), Key: &waCommon.MessageKey{ID: new("original")}}}, "", nil},
	} {
		got := deliver(t, conn, tc.message)
		if got["message"] != tc.text || got["edited_message_id"] != tc.id || got["message_id"] != "event" {
			t.Errorf("%s: got %v, want the text %q and the original ID %v", name, got, tc.text, tc.id)
		}
	}
}
