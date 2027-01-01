package warming

import (
	"slices"
	"testing"

	"charon/internal/dbtest"
)

// One worker runs the rooms of all users. A user with many rooms that wait for a
// long time must not keep the rooms of the others out of a pass.
func TestEveryOwnerGetsATurnInAPass(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
			(1, 'many', '1@example.com', 'x', 'admin', true), (2, 'one', '2@example.com', 'x', 'admin', true),
			(3, 'two', '3@example.com', 'x', 'admin', true);
		INSERT INTO warming_scripts (id, title, category, created_by) VALUES (1, 's', 'casual', 1);
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, next_run_at, created_by)
			SELECT gen_random_uuid(), 'many ' || n, 'a', 'b', 1, 'ACTIVE', 'BOT_VS_BOT', NOW() - INTERVAL '1 hour' + n * INTERVAL '1 second', 1
			FROM generate_series(1, 30) n;
		INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, next_run_at, created_by) VALUES
			(gen_random_uuid(), 'one', 'a', 'b', 1, 'ACTIVE', 'BOT_VS_BOT', NOW() - INTERVAL '1 second', 2),
			(gen_random_uuid(), 'two', 'a', 'b', 1, 'ACTIVE', 'BOT_VS_BOT', NOW() - INTERVAL '2 seconds', 3),
			(gen_random_uuid(), 'two later', 'a', 'b', 1, 'ACTIVE', 'BOT_VS_BOT', NOW() + INTERVAL '1 hour', 3);`)

	rooms, err := GetActiveRoomsForWorker(5)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, room := range rooms {
		names = append(names, room.Name)
	}
	if want := []string{"many 1", "two", "one", "many 2", "many 3"}; !slices.Equal(names, want) {
		t.Errorf("the pass runs %q, want %q", names, want)
	}
}
