package service

import (
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/model"

	"go.mau.fi/whatsmeow/types/events"
)

// An instance can be deleted while its session is still in memory. The logout
// must complete, or the instance stays marked and never reconnects.
func TestLogoutCompletesWithoutTheInstanceRow(t *testing.T) {
	dbtest.UseSchema(t)
	conn := listenSocket(t, "gone")
	sessionsLock.Lock()
	sessions["gone"] = &model.Session{}
	sessionsLock.Unlock()
	t.Cleanup(func() { // The maps outlive a failed test.
		sessionsLock.Lock()
		delete(sessions, "gone")
		sessionsLock.Unlock()
		loggingOutLock.Lock()
		delete(loggingOut, "gone")
		loggingOutLock.Unlock()
	})

	func() {
		defer func() {
			if problem := recover(); problem != nil {
				t.Errorf("DeleteSession panicked: %v", problem)
			}
		}()
		if _, err := DeleteSession("gone"); err != nil {
			t.Errorf("DeleteSession: %v", err)
		}
	}()

	if isLoggingOut("gone") {
		t.Error("the instance is still marked as logging out")
	}
	var event struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("read the status event: %v", err)
	}
	if event.Data["status"] != "logged_out" || event.Data["connected_at"] != nil {
		t.Errorf("event = %v, want logged_out without a connection time", event.Data)
	}
}

// WhatsApp can also end the session itself, for example from the phone.
func TestRemoteLogoutCompletesWithoutTheInstanceRow(t *testing.T) {
	dbtest.UseSchema(t)
	defer func() {
		if problem := recover(); problem != nil {
			t.Errorf("handleLoggedOutEvent panicked: %v", problem)
		}
	}()
	eventHandler("gone")(&events.LoggedOut{Reason: events.ConnectFailureLoggedOut})
}
