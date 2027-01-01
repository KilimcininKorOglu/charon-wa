package worker

import (
	"context"
	"testing"
)

// The worker is a goroutine of the API process, so a panic in it stops the API for
// every user. A wrong interval must fall back to the default instead.
func TestInvalidIntervalDoesNotStopTheServer(t *testing.T) {
	for _, interval := range []string{"0", "-5", "often", ""} {
		t.Setenv("WARMING_WORKER_INTERVAL_SECONDS", interval)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		StartWarmingWorker(ctx, nil)
	}
}
