package ai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/config"
)

// thinkingModel answers as Gemini documents it: the tokens that the model thinks
// with count against maxOutputTokens, and the answer ends where the limit is.
func thinkingModel(t *testing.T, thoughts, answer int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			GenerationConfig struct {
				MaxOutputTokens int `json:"maxOutputTokens"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		words := min(max(request.GenerationConfig.MaxOutputTokens-thoughts, 0), answer)
		reason, parts := "STOP", ""
		if words < answer {
			reason = "MAX_TOKENS"
		}
		if words > 0 {
			parts = fmt.Sprintf(`{"text":%q}`, strings.TrimSpace(strings.Repeat("word ", words)))
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprintf(w, `{"candidates":[{"content":{"role":"model","parts":[%s]},"finishReason":%q}]}`, parts, reason); err != nil {
			t.Errorf("write response: %v", err)
		}
	}
}

// askModel asks for a reply of at most 150 tokens, the default of a room.
func askModel(t *testing.T, model http.HandlerFunc) (string, error) {
	t.Helper()
	server := httptest.NewServer(model)
	t.Cleanup(server.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", server.URL)
	previous := config.GeminiAPIKey
	config.GeminiAPIKey = "test-key"
	t.Cleanup(func() { config.GeminiAPIKey = previous })
	return GenerateReply("test-model", "PERSONA", []ConversationMessage{{"human", "hello"}}, 0.7, 150)
}

// A model that thinks before it answers must still give a complete reply.
func TestThinkingLeavesRoomForTheReply(t *testing.T) {
	reply, err := askModel(t, thinkingModel(t, 2000, 100))
	if err != nil {
		t.Fatal(err)
	}
	if words := len(strings.Fields(reply)); words != 100 {
		t.Errorf("reply has %d words, want all 100", words)
	}
}

// The operator sees in the log why an answer is empty.
func TestEmptyReplyNamesTheReason(t *testing.T) {
	_, err := askModel(t, thinkingModel(t, 1_000_000, 100))
	if err == nil || !strings.Contains(err.Error(), "MAX_TOKENS") {
		t.Errorf("error = %v, want the finish reason MAX_TOKENS", err)
	}
}
