package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charon/config"
	"charon/internal/model"
	"charon/internal/ws"

	"github.com/gorilla/websocket"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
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

// knownLIDs resolves one hidden ID of WhatsApp to a phone number.
type knownLIDs struct{ store.LIDStore }

func (knownLIDs) GetPNForLID(_ context.Context, lid types.JID) (types.JID, error) {
	if lid.User == "111" {
		return types.NewJID("905550000000", types.DefaultUserServer), nil
	}
	return types.EmptyJID, nil
}

// "from" names the person who wrote. An answer goes to "chat", which is the
// group of a group message and a phone number where WhatsApp hides it.
func TestIncomingMessageNamesItsChat(t *testing.T) {
	conn := listenSocket(t, "instance-a")
	sessionsLock.Lock()
	sessions["instance-a"] = &model.Session{Client: &whatsmeow.Client{Store: &store.Device{LIDs: knownLIDs{}}}}
	sessionsLock.Unlock()
	t.Cleanup(func() {
		sessionsLock.Lock()
		defer sessionsLock.Unlock()
		delete(sessions, "instance-a")
	})

	person := types.NewJID("905550000000", types.DefaultUserServer)
	group := types.NewJID("120363000000000000", types.GroupServer)
	channel, bot := types.NewJID("120363000000000001", types.NewsletterServer), types.NewJID("333", types.BotServer)
	hidden := func(user string) types.JID { return types.NewJID(user, types.HiddenUserServer) }
	for name, tc := range map[string]struct {
		source types.MessageSource
		want   string
	}{
		"person":                   {types.MessageSource{Chat: person, Sender: person}, "905550000000@s.whatsapp.net"},
		"person on a second phone": {types.MessageSource{Chat: person, Sender: types.NewADJID("905550000000", 0, 2)}, "905550000000@s.whatsapp.net"},
		"group":                    {types.MessageSource{Chat: group, Sender: person, IsGroup: true}, "120363000000000000@g.us"},
		"group with a hidden ID":   {types.MessageSource{Chat: group, Sender: hidden("111"), IsGroup: true}, "120363000000000000@g.us"},
		"known hidden ID":          {types.MessageSource{Chat: hidden("111"), Sender: hidden("111")}, "905550000000@s.whatsapp.net"},
		"unknown hidden ID":        {types.MessageSource{Chat: hidden("222"), Sender: hidden("222")}, "222@lid"},
		"channel":                  {types.MessageSource{Chat: channel, Sender: channel}, "120363000000000001@newsletter"},
		"bot":                      {types.MessageSource{Chat: bot, Sender: bot}, "333@bot"},
	} {
		handleMessageEvent("instance-a", &events.Message{
			Info:    types.MessageInfo{MessageSource: tc.source, ID: "m1", Timestamp: time.Now()},
			Message: &waE2E.Message{Conversation: new("hello")},
		})
		var event struct {
			Data map[string]any `json:"data"`
		}
		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatalf("%s: read event: %v", name, err)
		}
		if event.Data["chat"] != tc.want {
			t.Errorf("%s: chat = %v, want %s", name, event.Data["chat"], tc.want)
		}
	}
}

// The README documents the message fields directly in "data".
func TestListenSocketReceivesTheDocumentedMessage(t *testing.T) {
	conn := listenSocket(t, "instance-a")

	handleMessageEvent("instance-a", &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("905550000000", types.DefaultUserServer),
				Sender: types.NewJID("905550000000", types.DefaultUserServer),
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
		"instance_id": "instance-a", "from": "905550000000@s.whatsapp.net", "from_me": false,
		"message": "hello", "is_group": false, "message_id": "m1", "push_name": "Ann",
	} {
		if event.Data[field] != want {
			t.Errorf("data.%s = %v, want %v", field, event.Data[field], want)
		}
	}
}
