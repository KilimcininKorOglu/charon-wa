package ws

import (
	"io"
	"log"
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
		hub.Publish(WsEvent{Event: EventInstanceStatusChanged})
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
