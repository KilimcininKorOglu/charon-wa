package worker

import (
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"
)

func seedDueRoom(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin');
		INSERT INTO warming_scripts (id, title, created_by) VALUES (1, 's', 1);
		INSERT INTO warming_script_lines (script_id, sequence_order, actor_role, message_content) VALUES (1, 1, 'ACTOR_A', 'one'), (1, 2, 'ACTOR_B', 'two');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, status, room_type, send_real_message, next_run_at, created_by)
			VALUES ('r', 'a', 'b', 1, 'ACTIVE', 'BOT_VS_BOT', false, NOW(), 1)`)
}

func sentLines(t *testing.T) int {
	t.Helper()
	var lines int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM warming_logs`).Scan(&lines); err != nil {
		t.Fatal(err)
	}
	return lines
}

// The worker reads up to 10 rooms and runs them one after the other, which can take
// minutes. A room must run as it is then, not as it was when the worker read it.
func TestWorkerRunsARoomOnlyWhileItIsDue(t *testing.T) {
	for name, tc := range map[string]struct {
		change string
		lines  int
	}{
		"unchanged":                  {`SELECT 1`, 1},
		"paused":                     {`UPDATE warming_rooms SET status = 'PAUSED'`, 0},
		"already sent by a replica":  {`UPDATE warming_rooms SET current_sequence = 1, next_run_at = NOW() + INTERVAL '5 seconds'`, 0},
		"deleted":                    {`DELETE FROM warming_rooms`, 0},
		"owner lost its permissions": {`UPDATE users SET is_active = false`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			seedDueRoom(t)
			rooms, err := warmingModel.GetActiveRoomsForWorker(10)
			if err != nil || len(rooms) != 1 {
				t.Fatalf("rooms = %v (%v), want one", rooms, err)
			}
			dbtest.MustExec(t, tc.change)

			if err := runRoom(rooms[0].ID, nil); err != nil {
				t.Fatal(err)
			}
			if lines := sentLines(t); lines != tc.lines {
				t.Errorf("%d lines were sent, want %d", lines, tc.lines)
			}
		})
	}
}
