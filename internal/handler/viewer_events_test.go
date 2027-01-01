package handler

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

// readUntilEnd returns the names of the events before "end", without "ready".
func readUntilEnd(t *testing.T, conn *websocket.Conn) []string {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var names []string
	for {
		var event ws.WsEvent
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatalf("read after %q: %v", names, err)
		}
		if event.Event == "end" {
			return names
		}
		if event.Event != "ready" {
			names = append(names, event.Event)
		}
	}
}

// waitForSocket returns when the hub delivers events to the socket. The dial
// returns before the server registers the client.
func waitForSocket(t *testing.T, hub *ws.Hub, conn *websocket.Conn) {
	t.Helper()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				hub.Publish(ws.WsEvent{Event: "ready"})
			}
		}
	}()
	_, _, err := conn.ReadMessage()
	close(stop)
	<-stopped
	if err != nil {
		t.Fatal(err)
	}
}

// Who scans the pairing code connects the own WhatsApp account to the instance.
// A viewer may not use an instance, so the events must not carry the code or the
// message texts to a viewer. The status is in the instance list too.
func TestViewerReceivesOnlyTheStatusOfAnInstance(t *testing.T) {
	seedWebhook(t)
	ws.SetInstanceAccessChecker(func(int, string) bool { return true })
	t.Cleanup(func() { ws.SetInstanceAccessChecker(nil) })
	hub := ws.NewHub()
	go hub.Run()
	e := echo.New()
	e.GET("/ws", WebSocketHandler(hub))
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)

	user := openSocket(t, server.URL+"/ws", newSession(t, 7, "user"))
	viewer := openSocket(t, server.URL+"/ws", newSession(t, 8, "viewer"))
	waitForSocket(t, hub, user)
	waitForSocket(t, hub, viewer)
	hub.Publish(ws.WsEvent{Event: ws.EventQRGenerated, Data: ws.QRGeneratedData{InstanceID: "hooked", QRData: "code"}})
	hub.Publish(ws.WsEvent{Event: ws.EventWarmingMessage, Data: ws.WarmingMessageData{SenderInstanceID: "hooked", Message: "text"}})
	hub.Publish(ws.WsEvent{Event: ws.EventInstanceStatusChanged, Data: ws.InstanceStatusChangedData{InstanceID: "hooked"}})
	hub.Publish(ws.WsEvent{Event: "end"})

	all := []string{ws.EventQRGenerated, ws.EventWarmingMessage, ws.EventInstanceStatusChanged}
	if got := readUntilEnd(t, user); !slices.Equal(got, all) {
		t.Errorf("a user received %q, want %q", got, all)
	}
	if got := readUntilEnd(t, viewer); !slices.Equal(got, all[2:]) {
		t.Errorf("a viewer received %q, want %q", got, all[2:])
	}
}

// The instance list must not give a viewer the pairing code either.
func TestInstanceListHidesThePairingCodeFromAViewer(t *testing.T) {
	seedWebhook(t)
	dbtest.MustExec(t, `UPDATE instances SET qr_code = 'pairing-code', qr_expires_at = NOW() + INTERVAL '1 minute'`)
	for role, id := range map[string]int64{"user": 7, "viewer": 8} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?all=true", nil), rec)
		c.Set("user_claims", &service.Claims{UserID: id, Role: role})
		if err := GetAllInstances(c); err != nil {
			t.Fatal(err)
		}
		if shown := strings.Contains(rec.Body.String(), "pairing-code"); shown != (role == "user") {
			t.Errorf("%s: code shown = %v: %s", role, shown, rec.Body)
		}
	}
}
