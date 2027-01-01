package helper

import (
	"slices"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// textsOf returns every text that the recipient of the messages can read.
func textsOf(messages []*waE2E.Message) []string {
	var texts []string
	for _, m := range messages {
		for _, text := range []string{
			m.GetConversation(), m.GetImageMessage().GetCaption(), m.GetVideoMessage().GetCaption(), m.GetDocumentMessage().GetCaption(),
		} {
			if text != "" {
				texts = append(texts, text)
			}
		}
	}
	return texts
}

// The recipient must get the text once, whatever file it belongs to. WhatsApp has
// no caption on audio.
func TestTextReachesTheRecipientWithEveryFile(t *testing.T) {
	for mediaType, filename := range map[string]string{
		"image": "a.png", "video": "a.mp4", "document": "a.pdf", "audio": "a.mp3",
	} {
		messages := CreateMediaMessages(whatsmeow.UploadResponse{}, nil, "call us back", filename, mediaType)
		if texts := textsOf(messages); !slices.Equal(texts, []string{"call us back"}) {
			t.Errorf("%s: the recipient reads %q, want the text once", mediaType, texts)
		}
	}
}

// A file without text stays one message.
func TestAudioWithoutTextIsOneMessage(t *testing.T) {
	for _, caption := range []string{"", "  \n"} {
		messages := CreateMediaMessages(whatsmeow.UploadResponse{}, nil, caption, "a.mp3", "audio")
		if len(messages) != 1 || messages[0].GetAudioMessage() == nil {
			t.Errorf("caption %q: got %v, want the audio only", caption, messages)
		}
	}
}
