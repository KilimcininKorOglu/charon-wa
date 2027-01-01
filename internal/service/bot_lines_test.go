package service

import (
	"testing"

	"charon/internal/dbtest"
)

// The schema gives the lines of ACTOR_B to the receiver, here a person. The bot must
// not answer itself with them, also in the last lines of the script.
func TestBotSendsOnlyItsOwnLines(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `INSERT INTO warming_script_lines (script_id, sequence_order, actor_role, message_content)
		VALUES (1, 2, 'ACTOR_B', 'two'), (1, 6, 'ACTOR_B', 'six')`)

	for range 2 {
		answer(activeRoom(t))
	}
	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE message_content IN ('one', 'five')`); n != 2 {
		t.Errorf("%d answers from the lines of the bot, want 2", n)
	}
	answer(activeRoom(t))
	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE message_content IN ('two', 'six')`); n != 0 {
		t.Errorf("the bot sent %d lines of the person", n)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM warming_rooms WHERE status = 'FINISHED'`); n != 1 {
		t.Error("the room is not finished after the last line of the bot")
	}
}
