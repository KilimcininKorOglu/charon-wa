package service

import (
	"testing"

	"charon/internal/dbtest"
)

// A person who gets no answer writes again. They must then get the line that could not
// be sent, or the conversation has a gap. The account has no connection here.
func TestUnsentScriptLineIsSentNextTime(t *testing.T) {
	dbtest.UseSchema(t)
	seedHumanRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET send_real_message = true`)
	answer(activeRoom(t))
	if n := countRows(t, `SELECT COUNT(*) FROM warming_logs WHERE status = 'FAILED' AND message_content = 'one'`); n != 1 {
		t.Fatalf("%d failed sends of the first line, want 1", n)
	}

	dbtest.MustExec(t, `UPDATE warming_rooms SET send_real_message = false`)
	answer(activeRoom(t))
	answer(activeRoom(t))
	for line, query := range map[string]string{
		"one":  `SELECT COUNT(*) FROM warming_logs WHERE status = 'SUCCESS' AND message_content = 'one'`,
		"five": `SELECT COUNT(*) FROM warming_logs WHERE status = 'SUCCESS' AND message_content = 'five'`,
	} {
		if n := countRows(t, query); n != 1 {
			t.Errorf("the line %q was sent %d times, want once", line, n)
		}
	}
}
