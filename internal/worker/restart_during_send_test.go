package worker

import (
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"
)

// A send takes up to half a minute. A change of the room during it, which the user saw
// succeed, must not be overwritten with the position of the sent line.
func TestSendKeepsAChangeOfTheRoom(t *testing.T) {
	for name, tc := range map[string]struct {
		change string
		want   int
	}{
		"no change":  {`SELECT 1`, 2},
		"restarted":  {`UPDATE warming_rooms SET current_sequence = 0, next_run_at = NOW()`, 0},
		"new script": {`INSERT INTO warming_scripts (id, title, created_by) VALUES (2, 'new', 1); UPDATE warming_rooms SET script_id = 2, current_sequence = 1`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			seedDueRoom(t)
			dbtest.MustExec(t, `UPDATE warming_rooms SET current_sequence = 1`)
			rooms, err := warmingModel.GetActiveRoomsForWorker(10)
			if err != nil || len(rooms) != 1 {
				t.Fatalf("rooms = %v (%v), want one", rooms, err)
			}
			dbtest.MustExec(t, tc.change)

			if err := advanceRoom(rooms[0], warmingModel.WarmingScriptLine{SequenceOrder: 2}, true, ""); err != nil {
				t.Fatal(err)
			}
			var position int
			if err := database.AppDB.QueryRow(`SELECT current_sequence FROM warming_rooms`).Scan(&position); err != nil {
				t.Fatal(err)
			}
			if position != tc.want {
				t.Errorf("position = %d, want %d", position, tc.want)
			}
		})
	}
}
