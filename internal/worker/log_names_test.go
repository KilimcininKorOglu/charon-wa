package worker

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"charon/internal/dbtest"
	warmingModel "charon/internal/model/warming"
)

// A user chooses the name of a room. A line break in it must not start a log line that
// looks like a message of the system.
func TestRoomNameCannotForgeALogLine(t *testing.T) {
	seedDueRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET name = E'room\nFORGED'`)
	rooms, err := warmingModel.GetActiveRoomsForWorker(10)
	if err != nil || len(rooms) != 1 {
		t.Fatalf("rooms = %v (%v), want one", rooms, err)
	}
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(output) })

	if err := runRoom(rooms[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	pauseRoom(rooms[0], warmingModel.WarmingScriptLine{}, nil, "a", "b", "not connected")
	if err := finishRoom(rooms[0], nil); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(logged.String(), "roomFORGED") || strings.Contains(logged.String(), "\nFORGED") {
		t.Errorf("log = %q, want the name on one line", logged)
	}
}
