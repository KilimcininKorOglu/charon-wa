package service

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/model"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// brokenNetwork returns the address of a proxy that drops every connection, and
// the number of connections it saw.
func brokenNetwork(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Errorf("close the proxy: %v", err)
		}
	})
	attempts := &atomic.Int32{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // The test ended and closed the listener.
			}
			attempts.Add(1)
			if err := conn.Close(); err != nil {
				return // No more attempts are counted, so the test fails.
			}
		}
	}()
	return "http://" + listener.Addr().String(), attempts
}

// registerDevices links a device for each instance, registers them and returns
// the sessions and the number of connection attempts. A device tries only once.
func registerDevices(t *testing.T, instanceIDs ...string) ([]*model.Session, *atomic.Int32) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.LinkDevices(t, instanceIDs...)
	attempts := &atomic.Int32{}
	dbtest.BlockWhatsApp(t, func() { attempts.Add(1) })
	stored, err := RegisterStoredDevices()
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range stored {
		session.Client.EnableAutoReconnect = false
		t.Cleanup(func() { DeleteSessionFromMemory(session.ID) })
	}
	return stored, attempts
}

// pauseBetweenDevices replaces the random pause until the test ends.
func pauseBetweenDevices(t *testing.T, pause time.Duration) {
	t.Helper()
	previous := storedDeviceDelay
	storedDeviceDelay = func() time.Duration { return pause }
	t.Cleanup(func() { storedDeviceDelay = previous })
}

// requireDisconnected fails the test unless the instance has a session and both
// the session and the row say that it is not connected.
func requireDisconnected(t *testing.T, id string) {
	t.Helper()
	session, err := GetSession(id)
	if err != nil || session.IsConnected {
		t.Errorf("%s: session %+v (%v), want a disconnected one", id, session, err)
	}
	if status, connected := storedStatus(t, database.AppDB, id); status != "disconnected" || connected {
		t.Errorf("%s: stored status = %q, connected = %v", id, status, connected)
	}
}

// The API answers before the accounts are connected. Every account is known from
// the start, and one that was logged out or deleted before its turn must not come
// online.
func TestStoredDevicesAreKnownBeforeTheyConnect(t *testing.T) {
	pauseBetweenDevices(t, 0)
	stored, attempts := registerDevices(t, "a", "b", "c")

	if len(stored) != 3 || attempts.Load() != 0 {
		t.Fatalf("%d sessions after %d connection attempts, want 3 after 0", len(stored), attempts.Load())
	}
	for _, id := range []string{"a", "b", "c"} {
		requireDisconnected(t, id)
	}

	if _, err := DeleteSession("b"); err != nil { // a logout
		t.Fatal(err)
	}
	if err := DeleteInstance("c"); err != nil {
		t.Fatal(err)
	}
	ConnectStoredDevices(t.Context(), stored)
	if n := attempts.Load(); n != 1 {
		t.Errorf("%d devices tried to connect, want only the remaining one", n)
	}
}

// A stop of the API must not wait for the accounts that are still to come.
func TestShutdownEndsTheConnectionOfStoredDevices(t *testing.T) {
	pauseBetweenDevices(t, time.Hour)
	stored, attempts := registerDevices(t, "a", "b")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	done := make(chan struct{})
	go func() { defer close(done); ConnectStoredDevices(ctx, stored) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection of the devices does not end with its context")
	}
	if n := attempts.Load(); n != 1 {
		t.Errorf("%d devices tried to connect, want only the first", n)
	}
}

// After a server or network failure every linked account reconnects by itself,
// and until then the API reports it as disconnected.
func TestStoredDeviceKeepsTryingToConnect(t *testing.T) {
	dbtest.UseSchema(t)
	const instanceID, jid = "offline", "905550000000:1@s.whatsapp.net"
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, jid, status, is_connected, created_at) VALUES ($1, $2, 'online', true, NOW())`, instanceID, jid)
	proxy, attempts := brokenNetwork(t)

	id, err := types.ParseJID(jid)
	if err != nil {
		t.Fatal(err)
	}
	client := whatsmeow.NewClient(&store.Device{ID: &id}, nil)
	if err := client.SetProxyAddress(proxy); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		client.Disconnect()
		DeleteSessionFromMemory(instanceID)
	})

	connectStoredDevice(registerStoredDevice(client, instanceID, jid))

	deadline := time.Now().Add(5 * time.Second)
	for attempts.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := attempts.Load(); n < 2 {
		t.Errorf("the device tried to connect %d time(s), want another attempt after the failure", n)
	}
	waitForRow(t, database.AppDB, `SELECT COUNT(*) FROM instances WHERE instance_id = $1 AND status = 'disconnected' AND NOT is_connected`, instanceID)

	session, err := GetSession(instanceID)
	if err != nil {
		t.Fatalf("the instance has no session: %v", err)
	}
	sessionsLock.RLock()
	defer sessionsLock.RUnlock()
	if session.IsConnected {
		t.Error("the session is reported as connected")
	}
}
