package service

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"charon/config"
	"charon/internal/dbtest"
)

// 0 is the lowest temperature, which gives the most constant answers.
func TestTemperatureZeroReachesTheAI(t *testing.T) {
	previous := config.AIDefaultTemperature
	config.AIDefaultTemperature = 0.7
	t.Cleanup(func() { config.AIDefaultTemperature = previous })
	sent := -1.0
	useAI(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			GenerationConfig struct {
				Temperature float64 `json:"temperature"`
			} `json:"generationConfig"`
		}
		body.GenerationConfig.Temperature = -1 // stays when the request names none
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("read request: %v", err)
		}
		sent = body.GenerationConfig.Temperature
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	})
	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_temperature = 0`)

	answer(activeRoom(t))

	if sent != 0 {
		t.Errorf("temperature = %v, want 0", sent)
	}
}
