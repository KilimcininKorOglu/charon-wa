package service

import (
	"testing"

	"charon/database"
	"charon/internal/dbtest"
)

// A logout is meant for good. WhatsApp cannot confirm it while the account is
// offline, but the account must not come back with the next start of the API.
func TestOfflineLogoutIsNotUndoneByARestart(t *testing.T) {
	registerDevices(t, "a", "b")

	confirmed, err := DeleteSession("a")
	if err != nil {
		t.Fatal(err)
	}
	if confirmed {
		t.Error("the logout counts as confirmed, but WhatsApp was not reached")
	}
	if status, connected := storedStatus(t, database.AppDB, "a"); status != "logged_out" || connected {
		t.Errorf("stored status = %q, connected = %v, want logged_out", status, connected)
	}

	DeleteSessionFromMemory("b") // the end of the process
	stored, err := RegisterStoredDevices()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].ID != "b" {
		t.Errorf("%d accounts come back, want only the one that was not logged out", len(stored))
	}
}

// When the keys cannot be deleted, the account would come back. The caller must
// learn that, and can repeat the logout.
func TestLogoutThatKeepsTheKeysFails(t *testing.T) {
	registerDevices(t, "a")
	before, connectedBefore := storedStatus(t, database.AppDB, "a")
	dbtest.MustExec(t, `ALTER TABLE whatsmeow_device RENAME TO unavailable`)

	if _, err := DeleteSession("a"); err == nil {
		t.Error("the logout reports success")
	}
	if status, connected := storedStatus(t, database.AppDB, "a"); status != before || connected != connectedBefore {
		t.Errorf("the failed logout changed the status from %q to %q", before, status)
	}

	dbtest.MustExec(t, `ALTER TABLE unavailable RENAME TO whatsmeow_device`)
	if _, err := DeleteSession("a"); err != nil {
		t.Errorf("the second logout: %v", err)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM whatsmeow_device`); n != 0 {
		t.Errorf("%d devices are stored, want none", n)
	}
}
