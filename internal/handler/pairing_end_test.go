package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
	"go.mau.fi/whatsmeow"
)

// startPairing runs a pairing whose library part stopped without an event, as after a
// logout. The returned channel closes when the pairing ends.
func startPairing(t *testing.T, limit time.Duration) <-chan struct{} {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	t.Cleanup(cancel)
	qrCancelMutex.Lock()
	qrCancelFuncs["a"] = cancel
	qrCancelMutex.Unlock()
	t.Cleanup(func() {
		qrCancelMutex.Lock()
		delete(qrCancelFuncs, "a")
		qrCancelMutex.Unlock()
	})
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		followPairing(ctx, "a", make(chan whatsmeow.QRChannelItem))
	}()
	return ended
}

func callInstance(t *testing.T, handle echo.HandlerFunc) int {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodDelete, "/", nil), rec)
	c.SetParamNames("instanceId")
	c.SetParamValues("a")
	if err := handle(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

func requireEnd(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Error("the pairing still runs, so the instance refuses every new one")
	}
}

// A pairing that never ends refuses every new one of its instance. The cancellation,
// the time limit and the deletion of the instance must end it.
func TestSilentPairingEnds(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, status) VALUES ('a', 'logged_out')`)

	t.Run("cancelled", func(t *testing.T) {
		ended := startPairing(t, time.Minute)
		if status := callInstance(t, CancelQR); status != http.StatusOK {
			t.Errorf("status = %d, want 200", status)
		}
		requireEnd(t, ended)
	})
	t.Run("time limit", func(t *testing.T) { requireEnd(t, startPairing(t, 50*time.Millisecond)) })
	t.Run("deleted", func(t *testing.T) {
		ended := startPairing(t, time.Minute)
		if status := callInstance(t, DeleteInstance); status != http.StatusOK {
			t.Errorf("status = %d, want 200", status)
		}
		requireEnd(t, ended)
	})
}
