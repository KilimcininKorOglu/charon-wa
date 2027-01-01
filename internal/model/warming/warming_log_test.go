package warming

import (
	"database/sql"
	"os"
	"slices"
	"testing"

	"charon/database"

	_ "github.com/lib/pq"
)

const (
	roomOfUser7 = "00000000-0000-0000-0000-00000000000a"
	roomOfUser8 = "00000000-0000-0000-0000-00000000000b"
)

// useSeededLogs points database.AppDB at TEST_DATABASE_URL. Only PostgreSQL can
// evaluate the ownership filter, so the test is skipped without that variable.
// The tables are temporary and shadow real ones, so no stored data is touched.
func useSeededLogs(t *testing.T) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	// Temporary tables exist on one connection only.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	previous := database.AppDB
	database.AppDB = db
	t.Cleanup(func() {
		database.AppDB = previous
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	_, err = db.Exec(`
		CREATE TEMP TABLE warming_rooms (id UUID, created_by INT);
		CREATE TEMP TABLE warming_logs (
			id BIGSERIAL, room_id UUID, script_line_id INT, sender_instance_id TEXT DEFAULT 's',
			receiver_instance_id TEXT DEFAULT 'r', message_content TEXT, status TEXT DEFAULT 'SUCCESS',
			error_message TEXT, created_by INT, executed_at TIMESTAMPTZ DEFAULT NOW());
		INSERT INTO warming_rooms VALUES
			('00000000-0000-0000-0000-00000000000a', 7),
			('00000000-0000-0000-0000-00000000000b', 8),
			('00000000-0000-0000-0000-00000000000c', NULL);
		INSERT INTO warming_logs (room_id, created_by, message_content) VALUES
			('00000000-0000-0000-0000-00000000000a', 7, 'own of 7'),
			('00000000-0000-0000-0000-00000000000a', NULL, 'worker of 7'),
			('00000000-0000-0000-0000-00000000000b', 8, 'own of 8'),
			('00000000-0000-0000-0000-00000000000b', NULL, 'worker of 8'),
			('00000000-0000-0000-0000-00000000000c', NULL, 'worker of nobody');`)
	if err != nil {
		t.Fatalf("seed test database: %v", err)
	}
}

func listedMessages(t *testing.T, roomID string, userID int64, isAdmin bool) []string {
	t.Helper()
	logs, total, err := GetAllWarmingLogs(roomID, "SUCCESS", 100, 0, userID, isAdmin)
	if err != nil {
		t.Fatalf("GetAllWarmingLogs: %v", err)
	}
	if total != len(logs) {
		t.Errorf("total = %d for %d visible logs", total, len(logs))
	}
	var messages []string
	for _, log := range logs {
		messages = append(messages, log.MessageContent)
	}
	slices.Sort(messages)
	return messages
}

// A log without an owner belongs to the owner of its room. The list must not
// show it to another user, because it holds the messages of that user.
func TestWarmingLogListShowsOnlyLogsOfOwnRooms(t *testing.T) {
	useSeededLogs(t)

	cases := map[string]struct {
		roomID  string
		userID  int64
		isAdmin bool
		want    []string
	}{
		"user without room filter":          {"", 7, false, []string{"own of 7", "worker of 7"}},
		"user with own room":                {roomOfUser7, 7, false, []string{"own of 7", "worker of 7"}},
		"user without any room":             {"", 9, false, nil},
		"admin sees the logs of every room": {"", 1, true, []string{"own of 7", "own of 8", "worker of 7", "worker of 8", "worker of nobody"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := listedMessages(t, tc.roomID, tc.userID, tc.isAdmin); !slices.Equal(got, tc.want) {
				t.Errorf("messages = %q, want %q", got, tc.want)
			}
		})
	}

	if logs, _, err := GetAllWarmingLogs(roomOfUser8, "", 100, 0, 7, false); err == nil {
		t.Errorf("user 7 read %d logs of a foreign room, want an error", len(logs))
	}
}
