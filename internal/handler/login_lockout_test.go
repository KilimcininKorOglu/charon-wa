package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// loginFrom signs in as the admin from an address and returns the status.
func loginFrom(t *testing.T, address, password string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"admin","password":"`+password+`"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.RemoteAddr = address
	rec := httptest.NewRecorder()
	if err := LoginUser(echo.New().NewContext(req, rec)); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

// The name of the seeded admin is public. Wrong logins of a stranger must lock out
// the stranger, in the whole IPv6 network, and not the owner.
func TestStrangerCannotLockTheAdminOut(t *testing.T) {
	useAuditData(t)
	setPassword(t, "admin", "right-pw")
	for range 6 {
		loginFrom(t, "[2001:db8:0:1::1]:1234", "wrong-pw")
	}

	if status := loginFrom(t, "192.0.2.1:1234", "right-pw"); status != http.StatusOK {
		t.Errorf("login of the owner = %d, want 200", status)
	}
	if status := loginFrom(t, "[2001:db8:0:1::2]:1234", "right-pw"); status != http.StatusUnauthorized {
		t.Errorf("login from the network of the stranger = %d, want 401", status)
	}
}
