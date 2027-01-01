package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charon/config"
	"charon/internal/ws"

	"github.com/gorilla/websocket"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// listenSocket returns a WebSocket that receives the messages of one instance.
func listenSocket(t *testing.T, instanceID string) *websocket.Conn {
	t.Helper()
	hub := ws.NewHub()
	go hub.Run()
	previousHub, previousFlag := Realtime, config.EnableWebsocketIncomingMessage
	Realtime, config.EnableWebsocketIncomingMessage = hub, true
	t.Cleanup(func() { Realtime, config.EnableWebsocketIncomingMessage = previousHub, previousFlag })

	registered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(registered)
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		client := ws.NewClient(hub, conn, 7, true)
		client.InstanceID = instanceID
		// The second registration returns only after the hub stored the first.
		hub.Register(client)
		hub.Register(client)
		go client.WritePump()
	}))
	t.Cleanup(server.Close)

	conn, response, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close handshake body: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("close socket: %v", err)
		}
	})
	<-registered
	return conn
}

// The README documents the message fields directly in "data".
func TestListenSocketReceivesTheDocumentedMessage(t *testing.T) {
	conn := listenSocket(t, "instance-a")

	handleMessageEvent("instance-a", &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("919000000000", types.DefaultUserServer),
				Sender: types.NewJID("919000000000", types.DefaultUserServer),
			},
			ID: "m1", PushName: "Ann", Timestamp: time.Unix(time.Now().Unix(), 0),
		},
		Message: &waE2E.Message{Conversation: new("hello")},
	})

	var event struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if event.Event != "incoming_message" {
		t.Errorf("event = %q, want incoming_message", event.Event)
	}
	for field, want := range map[string]any{
		"instance_id": "instance-a", "from": "919000000000@s.whatsapp.net", "from_me": false,
		"message": "hello", "is_group": false, "message_id": "m1", "push_name": "Ann",
	} {
		if event.Data[field] != want {
			t.Errorf("data.%s = %v, want %v", field, event.Data[field], want)
		}
	}
}
