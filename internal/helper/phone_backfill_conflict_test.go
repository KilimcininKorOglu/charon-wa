package helper_test

import (
	"testing"

	"charon/config"
	"charon/internal/dbtest"
	"charon/internal/helper"
)

// The conversion runs once. A room whose number another active room already has must not
// keep the numbers of all later rooms, also of other users, in the old form.
func TestConflictingRoomDoesNotStopTheConversion(t *testing.T) {
	db := dbtest.UseSchema(t)
	previous := config.PhoneRegion()
	t.Cleanup(func() { config.SetPhoneRegion(previous) })
	if !config.SetPhoneRegion("TR") {
		t.Fatal("the region TR is unknown")
	}
	dbtest.MustExec(t, `
		INSERT INTO warming_scripts (id, title) VALUES (1, 's');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, room_type, status, whitelisted_number, updated_at) VALUES
			('older', 'a', '', 1, 'HUMAN_VS_BOT', 'ACTIVE', '905550000000', NOW() - INTERVAL '2 days'),
			('newer', 'a', '', 1, 'HUMAN_VS_BOT', 'ACTIVE', '05550000000', NOW() - INTERVAL '1 day'),
			('other', 'b', '', 1, 'HUMAN_VS_BOT', 'ACTIVE', '05550000001', NOW())`)

	helper.RunPhoneBackfill()

	for name, want := range map[string]string{"older": "905550000000", "newer": "05550000000", "other": "905550000001"} {
		var number string
		if err := db.QueryRow(`SELECT whitelisted_number FROM warming_rooms WHERE name = $1`, name).Scan(&number); err != nil {
			t.Fatal(err)
		}
		if number != want {
			t.Errorf("room %s: number = %s, want %s", name, number, want)
		}
	}
}
