package handler

import (
	"net/http"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/ws"
)

// A user who cancels must not see an error for it, and a user who did not scan in time
// must not read that somebody cancelled.
func TestEndOfAPairingIsAnnouncedOnce(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, status) VALUES ('a', 'logged_out')`)
	requireEvent := func(recorder *eventRecorder, want string) {
		t.Helper()
		if len(recorder.events) != 1 || recorder.events[0].Event != want {
			t.Errorf("events = %+v, want one %s", recorder.events, want)
		}
	}

	recorder := recordEvents(t)
	ended := startPairing(t, time.Minute)
	if status := callInstance(t, CancelQR); status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	requireEnd(t, ended)
	requireEvent(recorder, ws.EventQRCancelled)

	recorder = recordEvents(t)
	requireEnd(t, startPairing(t, 50*time.Millisecond))
	requireEvent(recorder, ws.EventQRTimeout)
}
