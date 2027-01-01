package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// The hub decides with the user ID which events a client may see, so the
// client must carry the identity that the auth middleware stored.
func TestListenClientCarriesTheCallerIdentity(t *testing.T) {
	for role, isAdmin := range map[string]bool{"admin": true, "user": false} {
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/listen/a", nil), httptest.NewRecorder())
		// The auth middleware stores the ID as int64.
		c.Set("user_id", int64(7))
		c.Set("role", role)

		client := newListenClient(c, ws.NewHub(), nil, "a")
		if client.UserID != 7 || client.IsAdmin != isAdmin || client.InstanceID != "a" {
			t.Errorf("%s: client = user %d, admin %t, instance %q; want user 7, admin %t, instance a",
				role, client.UserID, client.IsAdmin, client.InstanceID, isAdmin)
		}
	}
}
