package warming

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"
	warmingModel "charon/internal/model/warming"

	"github.com/labstack/echo/v4"
)

// seedScriptLines gives script 5 the lines 1, 3, 4 and 5 with the IDs 101 to 104, as after
// the deletion of a line. The room has sent the lines up to the position.
func seedScriptLines(t *testing.T, position int) {
	t.Helper()
	seedInvalidInput(t)
	dbtest.MustExec(t, `INSERT INTO warming_script_lines (id, script_id, sequence_order, actor_role, message_content, typing_duration_sec) VALUES
		(101, 5, 1, 'ACTOR_A', 'one', 1), (102, 5, 3, 'ACTOR_A', 'two', 1), (103, 5, 4, 'ACTOR_A', 'three', 1), (104, 5, 5, 'ACTOR_A', 'four', 1)`)
	dbtest.MustExec(t, `UPDATE warming_rooms SET current_sequence = $1`, position)
}

// reorder gives the lines new numbers as the owner of the script.
func reorder(t *testing.T, lines string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"lines":`+lines+`}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("scriptId")
	c.SetParamValues("5")
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if err := ReorderWarmingScriptLines(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

// remainingLines returns the texts that the room still sends.
func remainingLines(t *testing.T) string {
	t.Helper()
	var position int
	if err := database.AppDB.QueryRow(`SELECT current_sequence FROM warming_rooms`).Scan(&position); err != nil {
		t.Fatal(err)
	}
	var texts []string
	for {
		line, err := warmingModel.GetNextAvailableScriptLine(5, position)
		if errors.Is(err, sql.ErrNoRows) {
			return strings.Join(texts, " ")
		}
		if err != nil {
			t.Fatal(err)
		}
		texts, position = append(texts, line.MessageContent), line.SequenceOrder
	}
}

// A room stores the number of its last line. When the lines get new numbers, it must
// send each line that is still ahead, and none that it already sent.
func TestRenumberedScriptKeepsTheRestOfARoom(t *testing.T) {
	for name, tc := range map[string]struct {
		position    int
		lines, want string
	}{
		"two sent lines change places": {4, `[{"id":102,"sequenceOrder":1},{"id":101,"sequenceOrder":2},{"id":103,"sequenceOrder":3},{"id":104,"sequenceOrder":4}]`, "four"},
		"the last sent line moves up":  {4, `[{"id":101,"sequenceOrder":1},{"id":103,"sequenceOrder":2},{"id":102,"sequenceOrder":3},{"id":104,"sequenceOrder":4}]`, "four"},
		"the rest changes places":      {3, `[{"id":101,"sequenceOrder":1},{"id":102,"sequenceOrder":2},{"id":104,"sequenceOrder":3},{"id":103,"sequenceOrder":4}]`, "four three"},
		"a room that did not start":    {0, `[{"id":101,"sequenceOrder":1},{"id":102,"sequenceOrder":2},{"id":103,"sequenceOrder":3},{"id":104,"sequenceOrder":4}]`, "one two three four"},
		"larger numbers":               {4, `[{"id":101,"sequenceOrder":10},{"id":102,"sequenceOrder":20},{"id":103,"sequenceOrder":30},{"id":104,"sequenceOrder":40}]`, "four"},
		"only two lines":               {4, `[{"id":101,"sequenceOrder":3},{"id":102,"sequenceOrder":1}]`, "four"},
	} {
		t.Run(name, func(t *testing.T) {
			seedScriptLines(t, tc.position)
			if status := reorder(t, tc.lines); status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
			if got := remainingLines(t); got != tc.want {
				t.Errorf("remaining lines = %q, want %q", got, tc.want)
			}
		})
	}
}

// A refused change must leave the numbers and the room as they were.
func TestRefusedReorderKeepsTheRoom(t *testing.T) {
	seedScriptLines(t, 4)
	if status := reorder(t, `[{"id":101,"sequenceOrder":9},{"id":999,"sequenceOrder":1}]`); status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
	if got := remainingLines(t); got != "four" {
		t.Errorf("remaining lines = %q, want the last one", got)
	}
}
