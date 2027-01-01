package warming

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

// listPage reads one page as user 2 and returns the total and the IDs.
func listPage(t *testing.T, list echo.HandlerFunc, key, query string) (float64, []string) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?"+query, nil), rec)
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if err := list(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	var answer struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	total, ok := answer.Data["total"].(float64)
	entries, isList := answer.Data[key].([]any)
	if rec.Code != http.StatusOK || !ok || !isList {
		t.Fatalf("%s?%s: %d %.200s", key, query, rec.Code, rec.Body)
	}
	var ids []string
	for _, entry := range entries {
		record, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("%s: entry = %v", key, entry)
		}
		ids = append(ids, fmt.Sprint(record["id"]))
	}
	return total, ids
}

// A user with many records must reach each of them, also when they share their time.
// The total counts the records that the user can see and not those of others.
func TestWarmingListsReachEveryRecord(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `
		DELETE FROM warming_templates; DELETE FROM warming_scripts;
		INSERT INTO warming_scripts (id, title, category, created_by, created_at) SELECT 1000 + n, 'mine', 'c', 2, '2026-01-01' FROM generate_series(1, 501) n;
		INSERT INTO warming_scripts (title, category, created_by) VALUES ('foreign', 'c', 3);
		INSERT INTO warming_templates (category, name, created_by, structure) SELECT 'c', 'mine ' || n, 2, '[]' FROM generate_series(1, 501) n;
		INSERT INTO warming_templates (category, name, created_by, structure) VALUES ('c', 'foreign', 3, '[]');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, created_by, created_at)
			SELECT 'mine', 'a', 'b', 1001, 2, '2026-01-01' FROM generate_series(1, 501) n;
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, created_by) VALUES ('foreign', 'a', 'b', 1001, 3)`)

	for key, list := range map[string]echo.HandlerFunc{
		"rooms": GetAllWarmingRooms, "scripts": GetAllWarmingScripts, "templates": GetAllWarmingTemplates,
	} {
		seen := map[string]bool{}
		for page := 1; page <= 3; page++ {
			total, ids := listPage(t, list, key, fmt.Sprintf("limit=200&page=%d", page))
			if total != 501 {
				t.Errorf("%s: total = %v, want 501", key, total)
			}
			for _, id := range ids {
				seen[id] = true
			}
		}
		if len(seen) != 501 {
			t.Errorf("%s: the pages hold %d different records, want 501", key, len(seen))
		}
		if total, ids := listPage(t, list, key, "limit=-1&page=x"); total != 501 || len(ids) != 500 {
			t.Errorf("%s: invalid page: total = %v with %d records, want the first 500 of 501", key, total, len(ids))
		}
	}
}

// The filters narrow the list and its total.
func TestWarmingListFilters(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `
		DELETE FROM warming_templates; DELETE FROM warming_scripts;
		INSERT INTO warming_scripts (id, title, description, category, created_by) VALUES
			(1, 'Motor sale', 'x', 'business', 2), (2, 'Chat', 'about a MOTOR', 'casual', 2), (3, 'Chat', 'x', 'casual', NULL), (4, 'motor', 'x', 'business', 3);
		INSERT INTO warming_templates (category, name, created_by, structure) VALUES ('business', 'a', 2, '[]'), ('casual', 'b', NULL, '[]'), ('business', 'c', 3, '[]');
		INSERT INTO warming_rooms (name, sender_instance_id, receiver_instance_id, script_id, status, created_by) VALUES
			('r1', 'a', 'b', 1, 'PAUSED', 2), ('r2', 'a', 'b', 1, 'STOPPED', 2), ('r3', 'a', 'b', 1, 'PAUSED', 3)`)
	for _, tc := range []struct {
		list       echo.HandlerFunc
		key, query string
		want       int
	}{
		{GetAllWarmingScripts, "scripts", "q=motor", 2},
		{GetAllWarmingScripts, "scripts", "q=motor&category=casual", 1},
		{GetAllWarmingScripts, "scripts", "", 3},
		{GetAllWarmingTemplates, "templates", "category=business", 1},
		{GetAllWarmingTemplates, "templates", "", 2},
		{GetAllWarmingRooms, "rooms", "status=PAUSED", 1},
		{GetAllWarmingRooms, "rooms", "", 2},
	} {
		if total, ids := listPage(t, tc.list, tc.key, tc.query); int(total) != tc.want || len(ids) != tc.want {
			t.Errorf("%s?%s: total = %v with %d records, want %d", tc.key, tc.query, total, len(ids), tc.want)
		}
	}
}
