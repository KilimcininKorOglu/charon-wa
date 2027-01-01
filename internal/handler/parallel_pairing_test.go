package handler

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/service"
)

// requireNoPairing waits until no pairing of the instance runs.
func requireNoPairing(t *testing.T) {
	t.Helper()
	for range 300 {
		qrCancelMutex.RLock()
		_, running := qrCancelFuncs["a"]
		qrCancelMutex.RUnlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the pairing still runs, so the instance refuses every new one")
}

// Two open pages can ask for a QR code at the same moment. Only one pairing may run, or
// the end of one hides the other from the cancellation.
func TestOnlyOneOfParallelRequestsStartsAPairing(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.LinkDevices(t) // prepares an empty device store
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, status) VALUES ('a', 'logged_out')`)
	var hold chan struct{}
	dbtest.BlockWhatsApp(t, func() { <-hold })

	// The requests must meet within a part of a millisecond, so one round proves little.
	for round := range 40 {
		hold = make(chan struct{}) // keeps the pairing of this round running
		count := requestPairings(t, 20)
		close(hold)
		requireNoPairing(t)
		service.DeleteSessionFromMemory("a")
		if count[http.StatusOK] != 1 || count[http.StatusConflict] != 19 {
			t.Fatalf("round %d: answers = %v, want one 200 and 19 times 409", round, count)
		}
	}
}

// requestPairings sends the requests at once and counts the answers by their status.
func requestPairings(t *testing.T, requests int) map[int]int {
	t.Helper()
	statuses := make([]int, requests)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range requests {
		group.Go(func() {
			<-start
			statuses[i] = callInstance(t, GetQR)
		})
	}
	close(start)
	group.Wait()

	count := map[int]int{}
	for _, status := range statuses {
		count[status]++
	}
	return count
}

// A request that fails before the pairing starts must leave the instance free.
func TestFailedRequestBlocksNoPairing(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.LinkDevices(t, "a")
	stored, err := service.RegisterStoredDevices()
	if err != nil || len(stored) != 1 {
		t.Fatalf("%d sessions, %v", len(stored), err)
	}
	t.Cleanup(func() { service.DeleteSessionFromMemory("a") })
	stored[0].IsConnected = true
	if status := callInstance(t, GetQR); status != http.StatusOK {
		t.Errorf("status = %d, want 200 for a connected instance", status)
	}
	requireNoPairing(t)
}
