package handler

import (
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/model"
)

// The time columns of an instance have no time zone, and the API returns them as UTC.
// Neither the zone of the server nor that of the database may move them.
func TestInstanceTimesAreUTC(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("server", 3*60*60)
	t.Cleanup(func() { time.Local = previous })
	db := dbtest.UseSchema(t)
	db.SetMaxOpenConns(1) // the zone belongs to the connection
	dbtest.MustExec(t, `SET TIME ZONE 'Asia/Tokyo'; INSERT INTO instances (instance_id, status) VALUES ('a', 'online')`)

	publishQRCode("a", "code")
	requireRecent(t, "qr_expires_at", `SELECT EXTRACT(EPOCH FROM qr_expires_at - INTERVAL '60 seconds' - NOW() AT TIME ZONE 'UTC') FROM instances`)
	if err := model.UpdateInstanceOnConnected("a", "1@s.whatsapp.net", "1", "ios"); err != nil {
		t.Fatal(err)
	}
	requireRecent(t, "connected_at", `SELECT EXTRACT(EPOCH FROM connected_at - NOW() AT TIME ZONE 'UTC') FROM instances`)
	if err := model.UpdateInstanceOnDisconnected("a"); err != nil {
		t.Fatal(err)
	}
	requireRecent(t, "disconnected_at", `SELECT EXTRACT(EPOCH FROM disconnected_at - NOW() AT TIME ZONE 'UTC') FROM instances`)
}

func requireRecent(t *testing.T, column, query string) {
	t.Helper()
	var seconds float64
	if err := database.AppDB.QueryRow(query).Scan(&seconds); err != nil {
		t.Fatal(err)
	}
	if seconds < -10 || seconds > 10 {
		t.Errorf("%s is %.0f seconds away from now", column, seconds)
	}
}
