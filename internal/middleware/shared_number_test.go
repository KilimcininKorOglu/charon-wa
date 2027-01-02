package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// Two users can link the same phone, for example the one of their company. The newest
// connection belongs to one of them, and the other one must still reach the own account.
func TestSharedNumberLeadsToTheOwnAccount(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'user'), (9, 'u9', 'u9@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, phone_number, status, is_connected, connected_at) VALUES
			('of-7-old', '905550000000', 'online', true, '2026-01-01'), ('of-7', '905550000000', 'online', true, '2026-01-02'),
			('of-8', '905550000000', 'online', true, '2026-01-03');
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'of-7-old'), (7, 'of-7'), (8, 'of-8')`)

	for userID, want := range map[int64]int{7: http.StatusOK, 8: http.StatusOK, 9: http.StatusForbidden} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.Set("user_claims", &service.Claims{UserID: userID, Role: "user"})
		c.SetParamNames("phoneNumber")
		c.SetParamValues("+905550000000")
		if err := RequirePhoneNumberAccess()(func(c echo.Context) error { return c.NoContent(http.StatusOK) })(c); err != nil {
			t.Fatal(err)
		}
		if rec.Code != want {
			t.Errorf("user %d: status = %d, want %d", userID, rec.Code, want)
		}
	}
	for userID, want := range map[int64]string{7: "of-7", 8: "of-8"} {
		inst, err := model.GetActiveInstanceByPhoneNumber("+905550000000", &userID)
		if err != nil {
			t.Fatal(err)
		}
		if inst.InstanceID != want {
			t.Errorf("user %d: instance = %s, want %s", userID, inst.InstanceID, want)
		}
	}
}
