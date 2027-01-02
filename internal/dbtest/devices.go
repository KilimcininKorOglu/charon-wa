package dbtest

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"charon/database"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
)

// LinkDevices stores one linked WhatsApp device for each instance ID, with its
// instance row as it is while the account is connected. Call UseSchema first.
// The keys are random, so no device belongs to a real account.
func LinkDevices(t *testing.T, instanceIDs ...string) {
	t.Helper()
	// The library looks for this table in every schema and would take the one of
	// a test that runs at the same time for its own.
	MustExec(t, `CREATE TABLE whatsmeow_version (version INTEGER, compat INTEGER)`)
	container := sqlstore.NewWithDB(database.AppDB, "postgres", nil)
	if err := container.Upgrade(context.Background()); err != nil {
		t.Fatalf("create the device tables: %v", err)
	}
	previous := database.Container
	database.Container = container
	t.Cleanup(func() { database.Container = previous })

	for i, instanceID := range instanceIDs {
		id := types.NewADJID("905550000000", 0, uint8(i+1)) // #nosec G115 -- a test links a few devices
		device := container.NewDevice()
		device.ID = &id
		device.Account = &waAdv.ADVSignedDeviceIdentity{
			Details: []byte("test"), AccountSignature: bytes.Repeat([]byte{1}, 64),
			AccountSignatureKey: bytes.Repeat([]byte{1}, 32), DeviceSignature: bytes.Repeat([]byte{1}, 64),
		}
		if err := device.Save(context.Background()); err != nil {
			t.Fatalf("store the device of %s: %v", instanceID, err)
		}
		MustExec(t, `INSERT INTO instances (instance_id, jid, status, is_connected, created_at) VALUES ($1, $2, 'online', true, NOW())`, instanceID, id.String())
	}
}

// BlockWhatsApp lets every WhatsApp client that is created until the test ends
// fail to connect, without a request to the network. Each attempt calls dial.
func BlockWhatsApp(t *testing.T, dial func()) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = &http.Transport{Proxy: func(*http.Request) (*url.URL, error) {
		dial()
		return nil, errors.New("no network in tests")
	}}
	t.Cleanup(func() { http.DefaultTransport = previous })
}
