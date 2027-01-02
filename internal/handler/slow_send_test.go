package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"charon/config"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// A send can take longer than the server allows for other answers. Its client
// must still get the result, or it sends a delivered message again.
func TestSlowSendIsAnswered(t *testing.T) {
	previousMin, previousMax := config.TypingDelayMin, config.TypingDelayMax
	config.TypingDelayMin, config.TypingDelayMax = 2, 2
	t.Cleanup(func() { config.TypingDelayMin, config.TypingDelayMax = previousMin, previousMax })

	// The client has no connection, so the send fails after the typing delay.
	session := &model.Session{Client: whatsmeow.NewClient(&store.Device{}, nil)}
	e := echo.New()
	e.Use(middleware.Gzip()) // as in the real server
	e.POST("/send", func(c echo.Context) error {
		_, errResp := sendTextMessage(c, session, types.NewJID("905550000000", types.DefaultUserServer), "text")
		return errResp
	})
	server := httptest.NewUnstartedServer(e)
	server.Config.WriteTimeout = 300 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	resp, err := http.Post(server.URL+"/send", "application/json", nil)
	if err != nil {
		t.Fatalf("the client got no answer: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Errorf("close the answer: %v", err)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 for the failed send", resp.StatusCode)
	}
}
