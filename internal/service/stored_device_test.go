package service

import (
	"net"
	"sync/atomic"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"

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

// After a server or network failure every linked account reconnects by itself,
// and until then the API reports it as disconnected.
func TestStoredDeviceKeepsTryingToConnect(t *testing.T) {
	dbtest.UseSchema(t)
	const instanceID, jid = "offline", "919000000000:1@s.whatsapp.net"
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

	connectStoredDevice(client, instanceID, jid)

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
