package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

// A text that names no person or group must not give an empty result that looks
// like a real one.
func TestContactJIDNeedsAUser(t *testing.T) {
	for raw, valid := range map[string]bool{
		"905550000000@s.whatsapp.net": true,
		"222@lid":                     true,
		"1234567890123456@g.us":       true,
		"905550000000":                false,
		"@s.whatsapp.net":             false,
		"s.whatsapp.net":              false,
		"a.b.c@s.whatsapp.net":        false,
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.SetParamNames("jid")
		c.SetParamValues(raw)
		jid, err := contactJID(c)
		if valid && (err != nil || jid.String() != raw) {
			t.Errorf("%s: JID = %q, error = %v", raw, jid, err)
		}
		if !valid && (!errors.Is(err, ErrResponseWritten) || rec.Code != http.StatusBadRequest) {
			t.Errorf("%s: JID = %q, status = %d, want 400", raw, jid, rec.Code)
		}
	}
}
