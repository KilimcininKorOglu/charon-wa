package warming

import (
	"net/http"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
)

// A room needs its script, also after it finished. The user must learn why the script
// stays, and can delete it after the room.
func TestScriptOfARoomCannotBeDeleted(t *testing.T) {
	seedInvalidInput(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET status = 'FINISHED'`)

	status, answer := callTemplate(t, DeleteWarmingScript, "5", "", 2, "user")
	if status != http.StatusConflict || !strings.Contains(answer, "room still uses this script") {
		t.Errorf("used script: %d %s, want 409 with the reason", status, answer)
	}
	var n int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM warming_scripts WHERE id = 5`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d scripts (%v) after the refusal, want 1", n, err)
	}

	dbtest.MustExec(t, `DELETE FROM warming_rooms`)
	if status, answer := callTemplate(t, DeleteWarmingScript, "5", "", 2, "user"); status != http.StatusOK {
		t.Errorf("free script: %d %s, want 200", status, answer)
	}
}
