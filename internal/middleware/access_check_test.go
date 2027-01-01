package middleware

import (
	"bytes"
	"database/sql"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// accessStatus sends a request of the role through the guard and returns the status.
// The handler behind the guard answers 200.
func accessStatus(t *testing.T, guard echo.MiddlewareFunc, role, param, value string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	c.Set("user_claims", &service.Claims{UserID: 7, Role: role})
	c.Response().Header().Set(echo.HeaderXRequestID, "request-1")
	c.SetParamNames(param)
	c.SetParamValues(value)
	if err := guard(func(c echo.Context) error { return c.NoContent(http.StatusOK) })(c); err != nil {
		t.Fatal(err)
	}
	return rec.Code
}

// A failed query says nothing about the permission of the user. A client that gets
// 403 gives up, and the operator can find the reason only in the log.
func TestFailedAccessCheckIsNoMissingPermission(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, phone_number, status, is_connected) VALUES ('mine', '919000000001', 'online', true), ('foreign', '919000000002', 'online', true);
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'mine')`)
	instance, number := RequireInstanceAccess(), RequirePhoneNumberAccess()

	type request struct {
		guard              echo.MiddlewareFunc
		role, param, value string
		want               int
	}
	check := func(requests map[string]request) {
		t.Helper()
		for name, r := range requests {
			if status := accessStatus(t, r.guard, r.role, r.param, r.value); status != r.want {
				t.Errorf("%s: status = %d, want %d", name, status, r.want)
			}
		}
	}
	check(map[string]request{
		"own instance":     {instance, "user", "instanceId", "mine", 200},
		"foreign instance": {instance, "user", "instanceId", "foreign", 403},
		"no instance":      {instance, "user", "instanceId", "", 400},
		"viewer":           {instance, "viewer", "instanceId", "mine", 403},
		"own number":       {number, "user", "phoneNumber", "919000000001", 200},
		"foreign number":   {number, "user", "phoneNumber", "919000000002", 403},
		"unknown number":   {number, "user", "phoneNumber", "919000000003", 403},
		"admin":            {number, "admin", "phoneNumber", "919000000002", 200},
	})

	closed, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	open, output, logged := database.AppDB, log.Writer(), &bytes.Buffer{}
	database.AppDB = closed
	log.SetOutput(logged)
	defer func() {
		database.AppDB = open
		log.SetOutput(output)
	}()
	check(map[string]request{
		"instance without a database": {instance, "user", "instanceId", "mine", 500},
		"number without a database":   {number, "user", "phoneNumber", "919000000001", 500},
	})
	if lines := strings.Count(logged.String(), "request-1"); lines != 2 {
		t.Errorf("%d log lines name the request, want 2: %q", lines, logged)
	}
}
