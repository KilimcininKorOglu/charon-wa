package ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fill registers as many sockets as one user may have for an address.
func fill(h *Hub, userID int, instanceID string) []*Client {
	clients := make([]*Client, maxSocketsPerUser)
	for i := range clients {
		clients[i] = NewClient(h, nil, userID, false)
		clients[i].InstanceID = instanceID
		h.add(clients[i])
	}
	return clients
}

// Any account can open sockets, and each one costs memory. The limit of one user
// must not stop another user or another instance, and a closed socket frees a place.
func TestSocketsOfAUserAreLimited(t *testing.T) {
	hub := NewHub()
	first := fill(hub, 7, "")
	open := func(userID int, instanceID string) bool {
		client := NewClient(hub, nil, userID, false)
		client.InstanceID = instanceID
		hub.add(client)
		return hub.clients[client]
	}

	if open(7, "") || connectedClients(hub) != maxSocketsPerUser {
		t.Errorf("%d sockets are open, want at most %d", connectedClients(hub), maxSocketsPerUser)
	}
	if !open(8, "") || !open(7, "a") {
		t.Error("the limit of one user and address stops another one")
	}
	hub.dropClients(first[:1])
	if !open(7, "") {
		t.Error("a closed socket does not free its place")
	}
}

// The program behind a refused socket must learn why it was closed.
func TestRefusedSocketIsClosedWithAReason(t *testing.T) {
	hub := NewHub()
	fill(hub, 7, "")
	go hub.Run()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		client := NewClient(hub, conn, 7, false)
		hub.Register(client)
		go client.WritePump()
		go client.ReadPump()
	}))
	t.Cleanup(server.Close)

	conn, response, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseTryAgainLater) {
		t.Errorf("read = %v, want the close code %d", err, websocket.CloseTryAgainLater)
	}
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
}

// The access check is a database query, and the other users wait for it.
func TestAccessIsCheckedOncePerUserAndEvent(t *testing.T) {
	previous := instanceAccessChecker
	t.Cleanup(func() { instanceAccessChecker = previous })
	checks := map[int]int{}
	SetInstanceAccessChecker(func(userID int, _ string) bool {
		checks[userID]++
		return userID == 7
	})
	hub := NewHub()
	allowed, denied := fill(hub, 7, ""), fill(hub, 8, "")

	hub.deliver(WsEvent{Event: EventInstanceStatusChanged, InstanceID: "a"})

	if checks[7] != 1 || checks[8] != 1 {
		t.Errorf("access checks per user = %v, want 1 each", checks)
	}
	for i := range allowed {
		if len(allowed[i].send) != 1 || len(denied[i].send) != 0 {
			t.Fatalf("socket %d: user 7 got %d events, user 8 %d, want 1 and 0", i, len(allowed[i].send), len(denied[i].send))
		}
	}
	// A lost access holds from the next event on.
	SetInstanceAccessChecker(func(int, string) bool { return false })
	hub.deliver(WsEvent{Event: EventInstanceStatusChanged, InstanceID: "a"})
	if len(allowed[0].send) != 1 {
		t.Error("the access of the previous event was used again")
	}
}
