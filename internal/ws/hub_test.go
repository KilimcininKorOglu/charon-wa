package ws

import (
	"io"
	"log"
	"slices"
	"sync"
	"testing"
	"time"
)

// A client that stops reading must be disconnected without corrupting the
// client set for a BroadcastToInstance call that runs at the same moment.
// Run it with -race to report the unsynchronised access itself.
func TestSlowClientIsDroppedDuringInstanceBroadcast(t *testing.T) {
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })

	hub := NewHub()
	go hub.Run()

	const clientCount = 200
	clients := make([]*Client, clientCount)
	for i := range clients {
		clients[i] = NewClient(hub, nil, i, true)
		clients[i].InstanceID = "instance-a"
		hub.Register(clients[i])
	}

	stopBroadcasts := broadcastContinuously(hub, "instance-a")

	// Nobody drains the send buffers, so publishing past their capacity makes
	// the hub drop every client.
	for range cap(clients[0].send) + 1 {
		hub.Publish(WsEvent{Event: EventInstanceStatusChanged, InstanceID: "instance-a"})
	}

	deadline := time.Now().Add(10 * time.Second)
	for connectedClients(hub) > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	stopBroadcasts()

	if n := connectedClients(hub); n != 0 {
		t.Fatalf("%d clients with a full buffer are still registered, want 0", n)
	}
	for i, client := range clients {
		if !isClosedAfterDrain(client.send) {
			t.Fatalf("send channel of dropped client %d is still open", i)
		}
	}
}

// A client that listens to one instance receives the events of that instance
// only, also when its user may see more. Access is still checked per user.
func TestListenClientReceivesOnlyEventsOfItsInstance(t *testing.T) {
	previous := instanceAccessChecker
	t.Cleanup(func() { instanceAccessChecker = previous })
	// User 7 may see both instances, and user 8 none.
	SetInstanceAccessChecker(func(userID int, _ string) bool { return userID == 7 })

	events := []WsEvent{
		{Event: "a", InstanceID: "instance-a"},
		{Event: "b", InstanceID: "instance-b"},
		{Event: "global"},
	}
	cases := map[string]struct {
		userID     int
		isAdmin    bool
		instanceID string
		want       []string
	}{
		"admin listening to a":              {1, true, "instance-a", []string{"a"}},
		"user listening to a":               {7, false, "instance-a", []string{"a"}},
		"user who lost access to a":         {8, false, "instance-a", nil},
		"admin on the global socket":        {1, true, "", []string{"a", "b", "global"}},
		"user on the global socket":         {7, false, "", []string{"a", "b", "global"}},
		"user without instances, on global": {8, false, "", []string{"global"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			hub := NewHub()
			client := NewClient(hub, nil, tc.userID, tc.isAdmin)
			client.InstanceID = tc.instanceID
			hub.clients[client] = true

			for _, event := range events {
				hub.deliver(event)
			}
			close(client.send)
			var got []string
			for event := range client.send {
				got = append(got, event.Event)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("received %q, want %q", got, tc.want)
			}
		})
	}
}

// broadcastContinuously sends instance messages from several goroutines until
// the returned function is called.
func broadcastContinuously(h *Hub, instanceID string) func() {
	stop := make(chan struct{})
	var broadcasters sync.WaitGroup
	for range 4 {
		broadcasters.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					h.BroadcastToInstance(instanceID, map[string]any{"message": "hello"})
				}
			}
		})
	}
	return func() {
		close(stop)
		broadcasters.Wait()
	}
}

func connectedClients(h *Hub) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func isClosedAfterDrain(events chan WsEvent) bool {
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return true
			}
		default:
			return false
		}
	}
}
