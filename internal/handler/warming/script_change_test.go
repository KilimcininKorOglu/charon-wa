package warming

import (
	"net/http"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
)

// The position of a room counts the lines of its script. A new script must start at
// its first line, and an update that keeps the script must not start it again.
func TestNewScriptOfARoomStartsAtItsFirstLine(t *testing.T) {
	seedInvalidInput(t)
	dbtest.MustExec(t, `INSERT INTO warming_scripts (id, title, created_by) VALUES (6, 'new', 2); UPDATE warming_rooms SET current_sequence = 10`)
	for _, step := range []struct {
		body string
		want int
	}{{`{"name":"renamed"}`, 10}, {`{"scriptId":5}`, 10}, {`{"scriptId":6}`, 0}} {
		if status := updateRoom(t, step.body); status != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", step.body, status)
		}
		var position int
		if err := database.AppDB.QueryRow(`SELECT current_sequence FROM warming_rooms`).Scan(&position); err != nil {
			t.Fatal(err)
		}
		if position != step.want {
			t.Errorf("%s: position = %d, want %d", step.body, position, step.want)
		}
	}
}
