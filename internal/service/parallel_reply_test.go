package service

import (
	"sync"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
)

// Two messages can wait for their answers at the same time when the delay of the room
// is longer than the cooldown. Each of them must get its own line. The lock on the log
// holds the first answer between the choice of its line and the new position.
func TestParallelRepliesSendEachLineOnce(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	room := activeRoom(t)
	tx, err := database.AppDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`LOCK TABLE warming_logs IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}

	var replies sync.WaitGroup
	for range 2 {
		replies.Go(func() { answer(room) })
	}
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	replies.Wait()

	for line, query := range map[string]string{
		"one":  `SELECT COUNT(*) FROM warming_logs WHERE message_content = 'one'`,
		"five": `SELECT COUNT(*) FROM warming_logs WHERE message_content = 'five'`,
	} {
		if n := countRows(t, query); n != 1 {
			t.Errorf("the line %q was sent %d times, want once", line, n)
		}
	}
}
