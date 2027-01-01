package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
)

// claimAll claims messages until none is left and returns their destinations.
func claimAll(t *testing.T, group bool) []string {
	t.Helper()
	var claimed []string
	for {
		msg, err := ClaimPendingOutbox(context.Background(), claimFilter{clientID: 7, group: group})
		if errors.Is(err, sql.ErrNoRows) {
			slices.Sort(claimed)
			return claimed
		}
		if err != nil {
			t.Fatal(err)
		}
		claimed = append(claimed, msg.Destination)
	}
}

// A user can have a worker for persons and one for groups on the same application.
// Neither may take a message of the other, because it cannot deliver it.
func TestWorkerClaimsOnlyItsMessageType(t *testing.T) {
	groups := []string{"120363000000000000", "120363000000000000@g.us", "905550000000-1600000000", "905550000000-1600000000@g.us"}
	persons := []string{"+90 555-000-00 00", "+919000000000", "0555 000 00 00", "1-5550000000", "905550000000"}
	for name, group := range map[string]bool{"persons": false, "groups": true} {
		t.Run(name, func(t *testing.T) {
			useWorkerDatabase(t)
			for _, destination := range slices.Concat(groups, persons) {
				if _, err := OutboxDB.Exec(`INSERT INTO outbox (destination, messages, client_id) VALUES ($1, 'm', 7)`, destination); err != nil {
					t.Fatal(err)
				}
			}
			own, other := persons, groups
			if group {
				own, other = groups, persons
			}
			if got := claimAll(t, group); !slices.Equal(got, slices.Sorted(slices.Values(own))) {
				t.Errorf("claimed %q, want %q", got, own)
			}
			var waiting int
			if err := OutboxDB.QueryRow(`SELECT COUNT(*) FROM outbox WHERE status = 0`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting != len(other) {
				t.Errorf("%d messages of the other type wait, want %d", waiting, len(other))
			}
		})
	}
}
