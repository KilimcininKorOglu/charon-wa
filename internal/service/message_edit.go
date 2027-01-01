package service

import (
	"context"
	"log"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// messageContent returns the message that holds the text of the event. For an edit
// this is the new content, and the second value is the ID of the message that the
// person changed. It is empty for every other message.
func messageContent(instanceID string, v *events.Message) (*events.Message, string) {
	message := v.Message
	encrypted := message.GetSecretEncryptedMessage()
	editedID := ""
	if encrypted != nil && encrypted.GetSecretEncType() == waE2E.SecretEncryptedMessage_MESSAGE_EDIT {
		editedID = encrypted.GetTargetMessageKey().GetID()
		message = decryptEdit(instanceID, v)
	}
	if edit := message.GetProtocolMessage(); edit != nil && edit.GetType() == waE2E.ProtocolMessage_MESSAGE_EDIT {
		editedID = edit.GetKey().GetID()
		message = edit.GetEditedMessage()
	}
	if editedID == "" {
		return v, ""
	}
	// The new content can have the same wrappers as a first message.
	return (&events.Message{RawMessage: message}).UnwrapRaw(), editedID
}

// decryptEdit opens an edit that WhatsApp encrypted with the key of the original
// message. Without that key the receivers still learn which message changed.
func decryptEdit(instanceID string, v *events.Message) *waE2E.Message {
	session, err := GetSession(instanceID)
	if err != nil {
		log.Printf("⚠️ Cannot read an edited message of %s: %v", instanceID, err)
		return nil
	}
	message, err := session.Client.DecryptSecretEncryptedMessage(context.Background(), v)
	if err != nil {
		log.Printf("⚠️ Cannot read an edited message of %s: %v", instanceID, err)
		return nil
	}
	return message
}
