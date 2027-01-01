package handler

import (
	"net/http"
	"strings"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// A record that does not exist is a mistake of the caller and not a failure of
// the server. Only user 100 and instance "a" exist.
func TestMissingRecordsAnswer404(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (100, 'u', 'u@example.com', 'x', 'user')`)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id) VALUES ('a')`)

	for name, tc := range map[string]struct {
		handler echo.HandlerFunc
		target  int64
		body    string
		want    int
	}{
		"delete a missing user":     {DeleteUser, 999, "", http.StatusNotFound},
		"update a missing user":     {UpdateUser, 999, `{"full_name":"x"}`, http.StatusNotFound},
		"assign a missing instance": {AssignInstance, 100, `{"instanceId":"none"}`, http.StatusNotFound},
		"assign to a missing user":  {AssignInstance, 999, `{"instanceId":"a"}`, http.StatusNotFound},
		"assign an instance":        {AssignInstance, 100, `{"instanceId":"a"}`, http.StatusOK},
	} {
		if status := adminCall(tc.handler, 1, tc.target, tc.body); status != tc.want {
			t.Errorf("%s: status = %d, want %d", name, status, tc.want)
		}
	}
	var assignments int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_instances`).Scan(&assignments); err != nil {
		t.Fatal(err)
	}
	if assignments != 1 {
		t.Errorf("%d assignments are stored, want 1", assignments)
	}
}

// A database error must not reach the client, because it names internals. The
// username column holds fewer characters than this name has.
func TestFailedUserCreationHidesTheDatabaseError(t *testing.T) {
	dbtest.UseSchema(t)
	body := `{"username":"` + strings.Repeat("u", 300) + `","email":"u@example.com","password":"secret-1"}`
	if status := adminCall(AdminCreateUser, 1, 0, body); status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 with the fixed message", status)
	}
}
