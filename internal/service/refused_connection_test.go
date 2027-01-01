package service

import (
	"database/sql"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/model"

	"github.com/gorilla/websocket"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types/events"
)

// captureOutput returns what the function prints.
func captureOutput(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = previous }()
	run()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

// seedOnlineAccount stores a connected instance and its session.
func seedOnlineAccount(t *testing.T, instanceID string) *model.Session {
	t.Helper()
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, phone_number, status, is_connected) VALUES ($1, '919000000000', 'online', true)`, instanceID)
	session := &model.Session{Client: whatsmeow.NewClient(&store.Device{}, nil), IsConnected: true}
	sessionsLock.Lock()
	sessions[instanceID] = session
	sessionsLock.Unlock()
	t.Cleanup(func() { DeleteSessionFromMemory(instanceID) })
	return session
}

// storedStatus returns the status of an instance and whether it is connected.
func storedStatus(t *testing.T, db *sql.DB, instanceID string) (string, bool) {
	t.Helper()
	var status string
	var connected bool
	if err := db.QueryRow(`SELECT status, is_connected FROM instances WHERE instance_id = $1`, instanceID).Scan(&status, &connected); err != nil {
		t.Fatal(err)
	}
	return status, connected
}

// whatsmeow does not reconnect after these events and sends no Disconnected
// event. The account must not stay listed as online, the web UI must learn it,
// and the log must name the reason.
func TestRefusedConnectionIsReported(t *testing.T) {
	for name, tc := range map[string]struct {
		event  any
		reason string
	}{
		"ban":      {&events.TemporaryBan{Code: events.TempBanBlockedByUsers, Expire: time.Hour}, "too many people blocked you"},
		"outdated": {&events.ClientOutdated{}, "outdated"},
		"refused":  {&events.ConnectFailure{Reason: events.ConnectFailureBadUserAgent}, "user agent was rejected"},
		"replaced": {&events.StreamReplaced{}, "replaced"},
	} {
		t.Run(name, func(t *testing.T) {
			db := dbtest.UseSchema(t)
			conn := listenSocket(t, "refused")
			session := seedOnlineAccount(t, "refused")

			output := captureOutput(t, func() { eventHandler("refused")(tc.event) })

			if !strings.Contains(output, tc.reason) || !strings.Contains(output, "refused") {
				t.Errorf("the log does not name the instance and the reason %q: %q", tc.reason, output)
			}
			if session.IsConnected {
				t.Error("the session still counts as connected")
			}
			if status, connected := storedStatus(t, db, "refused"); status != "disconnected" || connected {
				t.Errorf("stored status = %q, connected = %v", status, connected)
			}
			if status := announcedStatus(t, conn); status != "disconnected" {
				t.Errorf("announced status = %q, want disconnected", status)
			}
		})
	}
}

// announcedStatus reads the next event, which must be a status change to a
// lost connection, and returns the status.
func announcedStatus(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	var event struct {
		Event string `json:"event"`
		Data  struct {
			Status      string `json:"status"`
			IsConnected bool   `json:"is_connected"`
		} `json:"data"`
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("read the status event: %v", err)
	}
	if event.Event != "INSTANCE_STATUS_CHANGED" || event.Data.IsConnected {
		t.Errorf("event = %+v, want a lost connection", event)
	}
	return event.Data.Status
}

// The log of a logout must tell a ban from a normal unlink.
func TestLogoutReasonIsLogged(t *testing.T) {
	dbtest.UseSchema(t)
	output := captureOutput(t, func() {
		eventHandler("gone")(&events.LoggedOut{OnConnect: true, Reason: events.ConnectFailureMainDeviceGone})
	})
	if !strings.Contains(output, "primary device was logged out") {
		t.Errorf("the log holds no reason: %q", output)
	}
}
