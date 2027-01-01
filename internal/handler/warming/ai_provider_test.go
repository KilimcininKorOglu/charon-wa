package warming

import (
	"net/http"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
)

// Charon always asks Google Gemini. A room that shows another provider would hide who
// gets the messages.
func TestOnlyASupportedAIProviderIsAccepted(t *testing.T) {
	seedInvalidInput(t)
	requireInvalid(t, invalidCase{
		handle:     CreateWarmingRoom,
		body:       `{"name":"r","senderInstanceId":"on","scriptId":5,"roomType":"HUMAN_VS_BOT","whitelistedNumber":"+919000000013","aiEnabled":true,"aiProvider":"openai"}`,
		wantStatus: http.StatusBadRequest, wantText: "aiProvider",
	})
	if status := updateRoom(t, `{"aiProvider":"openai"}`); status != http.StatusBadRequest {
		t.Errorf("update: status = %d, want 400", status)
	}
	if status := updateRoom(t, `{"aiProvider":"Gemini"}`); status != http.StatusOK {
		t.Errorf("supported provider: status = %d, want 200", status)
	}
	if got := storedProvider(t); got != "gemini" {
		t.Errorf("stored provider = %q, want gemini", got)
	}

	// Older versions stored any text.
	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_provider = 'openai'`)
	helper.InitCustomSchema()
	if got := storedProvider(t); got != "gemini" {
		t.Errorf("provider after the update = %q, want the real one", got)
	}
}

func storedProvider(t *testing.T) string {
	t.Helper()
	var provider string
	if err := database.AppDB.QueryRow(`SELECT ai_provider FROM warming_rooms WHERE id = $1`, storedRoom).Scan(&provider); err != nil {
		t.Fatal(err)
	}
	return provider
}
