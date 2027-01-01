package handler

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"charon/database"

	"github.com/labstack/echo/v4"
)

// storedTexts returns everything that the requests of the test could change.
func storedTexts(t *testing.T) string {
	t.Helper()
	var state string
	if err := database.AppDB.QueryRow(`SELECT
		(SELECT string_agg(concat_ws('|', id, username, email, full_name, avatar_url), ',' ORDER BY id) FROM users) || ';' ||
		(SELECT string_agg(concat_ws('|', instance_id, circle), ',' ORDER BY instance_id) FROM instances) || ';' ||
		(SELECT string_agg(concat_ws('|', id, name, application), ',' ORDER BY id) FROM api_keys)`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

// A client can shorten a text only when the answer names the field and its limit. The
// limit counts characters, not bytes, so a Turkish text has the same room.
func TestTooLongTextIsNamed(t *testing.T) {
	useAuditData(t)
	instance := map[string]string{"instanceId": "a"}
	for _, tc := range []struct {
		handle echo.HandlerFunc
		params map[string]string
		body   string // with %s for the value
		field  string
		limit  int
	}{
		{UpdateCurrentUser, nil, `{"full_name":"%s"}`, "full_name", 100},
		{UpdateCurrentUser, nil, `{"avatar_url":"%s"}`, "avatar_url", 500},
		{UpdateUser, map[string]string{"id": "2"}, `{"full_name":"%s"}`, "full_name", 100},
		{CreateAPIKey, nil, `{"name":"%s"}`, "name", 100},
		{CreateAPIKey, nil, `{"name":"k","application":"%s"}`, "application", 100},
		{AdminCreateUser, nil, `{"username":"%s","email":"n1@example.com","password":"secret-1"}`, "username", 50},
		{AdminCreateUser, nil, `{"username":"n2","email":"%s","password":"secret-1"}`, "email", 255},
		{AdminCreateUser, nil, `{"username":"n3","email":"n3@example.com","password":"secret-1","full_name":"%s"}`, "full_name", 100},
		{Login, nil, `{"circle":"%s"}`, "circle", 255},
		{UpdateInstanceFields, instance, `{"circle":"%s"}`, "circle", 255},
	} {
		before := storedTexts(t)
		rec := auditCall{handle: tc.handle, params: tc.params, body: fmt.Sprintf(tc.body, strings.Repeat("ş", tc.limit+1))}.send(t, true, "test")
		want := fmt.Sprintf("Field '%s' has more than %d characters", tc.field, tc.limit)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("long %s: %d %s, want 400 with %q", tc.field, rec.Code, rec.Body, want)
		}
		if after := storedTexts(t); after != before {
			t.Errorf("long %s changed the stored data to %.300s", tc.field, after)
		}
	}

	longest := auditCall{handle: UpdateCurrentUser, body: fmt.Sprintf(`{"full_name":"%s"}`, strings.Repeat("ş", 100))}.send(t, true, "test")
	if longest.Code != http.StatusOK {
		t.Errorf("longest full name: %d %s, want 200", longest.Code, longest.Body)
	}
}
