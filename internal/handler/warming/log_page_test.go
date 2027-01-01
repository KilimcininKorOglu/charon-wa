package warming

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

// The README promises "page" (from 1), "limit" and the number of all matching
// logs for this list. Room 1 of user 7 has five logs of the same moment, newest
// last, and the room of user 8 has one.
func TestWarmingLogListIsPaged(t *testing.T) {
	dbtest.UseSchema(t)
	const own, foreign = "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES
		(7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'user')`)
	dbtest.MustExec(t, `INSERT INTO warming_scripts (id, title, category, created_by) VALUES (5, 's', 'casual', 7)`)
	dbtest.MustExec(t, `INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, created_by)
		VALUES ($1, 'r1', 'a', 'b', 5, 7), ($2, 'r2', 'a', 'b', 5, 8)`, own, foreign)
	dbtest.MustExec(t, `INSERT INTO warming_logs (room_id, sender_instance_id, receiver_instance_id, message_content, status, created_by, executed_at)
		SELECT $1::uuid, 'a', 'b', 'm' || n, 'SUCCESS', 7, '2026-12-01'::timestamptz FROM generate_series(1, 5) n
		UNION ALL SELECT $2::uuid, 'a', 'b', 'foreign', 'SUCCESS', 8, '2026-12-01'::timestamptz`, own, foreign)

	for query, tc := range map[string]struct {
		status   int
		total    int
		messages []string
	}{
		"limit=2":                             {http.StatusOK, 5, []string{"m5", "m4"}},
		"limit=2&page=2":                      {http.StatusOK, 5, []string{"m3", "m2"}},
		"limit=2&page=3":                      {http.StatusOK, 5, []string{"m1"}},
		"limit=2&page=4":                      {http.StatusOK, 5, nil},
		"limit=2&page=0":                      {http.StatusOK, 5, []string{"m5", "m4"}},
		"limit=2&page=x":                      {http.StatusOK, 5, []string{"m5", "m4"}},
		"limit=500&page=9223372036854775807":  {http.StatusOK, 5, []string{"m5", "m4", "m3", "m2", "m1"}},
		"status=FAILED":                       {http.StatusOK, 0, nil},
		"roomId=" + foreign:                   {http.StatusForbidden, 0, nil},
		"roomId=not-a-room":                   {http.StatusBadRequest, 0, nil},
		"limit=2&page=2&roomId=" + own:        {http.StatusOK, 5, []string{"m3", "m2"}},
		"limit=2&page=3&status=SUCCESS":       {http.StatusOK, 5, []string{"m1"}},
		"limit=2&page=2&status=SOMETHING_ELS": {http.StatusBadRequest, 0, nil},
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?"+query, nil), rec)
		c.Set("user_id", int64(7))
		c.Set("role", "user")
		if err := GetAllWarmingLogs(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
			t.Fatalf("%s: %v", query, err)
		}
		var body struct {
			Data struct {
				Total int `json:"total"`
				Logs  []struct {
					MessageContent string `json:"messageContent"`
				} `json:"logs"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		var messages []string
		for _, log := range body.Data.Logs {
			messages = append(messages, log.MessageContent)
		}
		if rec.Code != tc.status || body.Data.Total != tc.total || !slices.Equal(messages, tc.messages) {
			t.Errorf("%s: %d, total %d, %q; want %d, total %d, %q",
				query, rec.Code, body.Data.Total, messages, tc.status, tc.total, tc.messages)
		}
	}
}
