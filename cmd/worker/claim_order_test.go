package main

import (
	"context"
	"slices"
	"testing"
)

// All messages of a batch get the same time. They must leave in the order in which the
// client sent them, which is the order of their IDs.
func TestBatchLeavesInItsOrder(t *testing.T) {
	useWorkerDatabase(t)
	// The rows lie in the table in another order than their IDs.
	if _, err := OutboxDB.Exec(`INSERT INTO outbox (id_outbox, destination, messages, client_id, insertDateTime)
		SELECT id, '919000000000', 'm', 7, '2026-01-01' FROM unnest(ARRAY[3, 1, 4, 2]) id`); err != nil {
		t.Fatal(err)
	}
	var claimed []int
	for range 4 {
		msg, err := ClaimPendingOutbox(context.Background(), claimFilter{clientID: 7})
		if err != nil {
			t.Fatal(err)
		}
		claimed = append(claimed, int(msg.ID))
	}
	if !slices.Equal(claimed, []int{1, 2, 3, 4}) {
		t.Errorf("claimed %v, want 1 to 4", claimed)
	}
}
