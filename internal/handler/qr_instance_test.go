package handler

import (
	"net/http"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"
)

// A page can still show an instance that somebody else deleted. An account that is linked
// to it would be in no list, and nobody could end it.
func TestQRCodeNeedsAStoredInstance(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id) VALUES ('other')`)
	if status := callInstance(t, GetQR); status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
	if session, err := service.GetSession("a"); err == nil {
		t.Errorf("the request created the session %v", session)
	}
	qrCancelMutex.RLock()
	defer qrCancelMutex.RUnlock()
	if _, running := qrCancelFuncs["a"]; running {
		t.Error("a pairing runs")
	}
}
