package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// A client can repeat a refused request without end, and it learns no instance
// ID that could remove anything. So a refusal must leave no session in memory.
func TestRefusedInstanceLeavesNoSession(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.LinkDevices(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id) VALUES ('of-7');
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'of-7');`)
	t.Setenv("MAX_INSTANCES_PER_USER", "1")

	for name, tc := range map[string]struct {
		claims *service.Claims
		want   int
	}{
		"limit reached":                 {&service.Claims{UserID: 7, Role: "user"}, http.StatusTooManyRequests},
		"user deleted in the meantime":  {&service.Claims{UserID: 99, Role: "user"}, http.StatusInternalServerError},
		"admin deleted in the meantime": {&service.Claims{UserID: 99, Role: "admin"}, http.StatusInternalServerError},
	} {
		before := len(service.GetAllSessions())
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"circle":"sales"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.Set("user_claims", tc.claims)
		if err := Login(c); !errors.Is(err, ErrResponseWritten) {
			t.Errorf("%s: error = %v, want a written refusal", name, err)
		}
		if rec.Code != tc.want {
			t.Errorf("%s: answer = %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
		if after := len(service.GetAllSessions()); after != before {
			t.Errorf("%s: %d sessions in memory, want %d", name, after, before)
		}
	}
	var instances int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM instances`).Scan(&instances); err != nil {
		t.Fatal(err)
	}
	if instances != 1 {
		t.Errorf("%d instances are stored, want only the first", instances)
	}
}
