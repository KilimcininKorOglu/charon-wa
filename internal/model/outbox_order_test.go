package model_test

import (
	"context"
	"slices"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/model"
)

// All messages of a batch get the same time. The pages of the list must still hold
// each message once, newest first.
func TestOutboxPagesKeepTheOrderOfABatch(t *testing.T) {
	dbtest.UseSchema(t)
	previous := database.OutboxDB
	database.OutboxDB = database.AppDB
	t.Cleanup(func() { database.OutboxDB = previous })
	// The rows lie in the table in another order than their IDs.
	dbtest.MustExec(t, `INSERT INTO outbox (id_outbox, destination, messages, insertDateTime)
		SELECT id, '919000000000', 'm', '2026-01-01' FROM unnest(ARRAY[4, 1, 6, 3, 2, 5]) id`)

	var listed []int64
	for page := 1; page <= 3; page++ {
		messages, total, err := model.ListOutboxMessages(context.Background(), model.OutboxFilter{Page: page, Limit: 2})
		if err != nil || total != 6 {
			t.Fatalf("page %d: total = %d, error = %v", page, total, err)
		}
		for _, message := range messages {
			listed = append(listed, int64(message.ID))
		}
	}
	if !slices.Equal(listed, []int64{6, 5, 4, 3, 2, 1}) {
		t.Errorf("listed %v, want 6 to 1", listed)
	}
}
