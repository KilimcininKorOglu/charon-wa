package handler

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// The worker of a config sends only from accounts assigned to its owner. The
// list must not offer a circle that sends nothing, also not to an admin.
func TestAvailableCirclesAreThoseOfTheOwnAccounts(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES
			(1, 'a1', 'a1@example.com', 'x', 'admin'), (2, 'a2', 'a2@example.com', 'x', 'admin'), (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, circle, used) VALUES
			('of-1', 'support', true), ('of-7', 'sales', true), ('unused', 'old', false);
		INSERT INTO user_instances (user_id, instance_id) VALUES (1, 'of-1'), (1, 'unused'), (7, 'of-7');`)

	for _, tc := range []struct {
		claims service.Claims
		want   []string
	}{
		{service.Claims{UserID: 1, Role: "admin"}, []string{"support"}},
		{service.Claims{UserID: 2, Role: "admin"}, nil},
		{service.Claims{UserID: 7, Role: "user"}, []string{"sales"}},
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest("GET", "/", nil), rec)
		c.Set("user_claims", &tc.claims)
		if err := GetAvailableCircles(c); err != nil {
			t.Fatal(err)
		}
		var answer struct {
			Data []string `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(answer.Data, tc.want) {
			t.Errorf("%s %d: circles = %v, want %v", tc.claims.Role, tc.claims.UserID, answer.Data, tc.want)
		}
	}
}
