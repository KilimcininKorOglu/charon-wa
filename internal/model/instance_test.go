package model

import (
	"testing"
	"time"

	"charon/internal/dbtest"
)

// The reader of an instance must return the values that the row holds. Status
// events take the phone number and the connection time from it.
func TestInstanceKeepsItsStoredValues(t *testing.T) {
	dbtest.UseSchema(t)
	moment := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	dbtest.MustExec(t, `INSERT INTO instances
		(instance_id, phone_number, jid, connected_at, disconnected_at, last_seen)
		VALUES ('a', '905550000000', '905550000000:1@s.whatsapp.net', $1, $1, $1)`, moment)

	inst, err := GetInstanceByInstanceID("a")
	if err != nil {
		t.Fatal(err)
	}
	for field, pair := range map[string][2]string{
		"phone number":    {inst.PhoneNumber.String, "905550000000"},
		"JID":             {inst.JID.String, "905550000000:1@s.whatsapp.net"},
		"connected at":    {inst.ConnectedAt.Time.Format(time.DateTime), "2026-12-01 10:30:00"},
		"disconnected at": {inst.DisconnectedAt.Time.Format(time.DateTime), "2026-12-01 10:30:00"},
		"last seen":       {inst.LastSeen.Time.Format(time.DateTime), "2026-12-01 10:30:00"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", field, pair[0], pair[1])
		}
	}
}
