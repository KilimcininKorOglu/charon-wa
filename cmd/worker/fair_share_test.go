package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"charon/internal/helper"
)

// timeSends starts an API with the connected instances of the users 7 and 8. It counts the
// sends of each text and notes when the last one arrived. Read both after the workers end.
func timeSends(t *testing.T) (client *CharonClient, sends map[string]int, last map[string]time.Duration) {
	t.Helper()
	var mu sync.Mutex
	sends, last = map[string]int{}, map[string]time.Duration{}
	started := time.Now()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(helper.OutboxWorkerHeader) == "" {
			t.Error("the API cannot tell the worker from another client")
		}
		reply := `{"success":true,"data":{"instances":[{"instanceId":"of-7","used":true,"isConnected":true,"circle":"sales"},{"instanceId":"of-8","used":true,"isConnected":true,"circle":"sales"}]}}`
		if strings.HasPrefix(r.URL.Path, "/api/send") {
			var send struct{ Message string }
			if err := json.NewDecoder(r.Body).Decode(&send); err != nil {
				t.Error(err)
			}
			mu.Lock()
			sends[send.Message]++
			last[send.Message] = time.Since(started)
			mu.Unlock()
			reply = `{"success":true}`
		}
		if _, err := io.WriteString(w, reply); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(api.Close)
	return NewCharonClient(api.URL, "key"), sends, last
}

// One user with many fast worker configs must not take the API away from the others. Each
// user gets at most 10 sends per second, whatever the number of configs.
func TestUserWithManyWorkersDoesNotSlowTheOthers(t *testing.T) {
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true), (8, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales'), ('of-8', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7'), (8, 'of-8');
		INSERT INTO outbox (destination, messages, application, client_id) SELECT '+905550000000', 'busy', 'a', 7 FROM generate_series(1, 100);
		INSERT INTO outbox (destination, messages, application, client_id) SELECT '+905550000000', 'quiet', 'a', 8 FROM generate_series(1, 5)`); err != nil {
		t.Fatal(err)
	}
	client, sends, last := timeSends(t)
	var workers sync.WaitGroup
	start := func(userID, count int) {
		for range count {
			workers.Go(func() {
				NewWorkerInstance(WorkerConfig{UserID: userID, Circle: "sales", Application: "*", MessageType: "direct"}, client).runCycle()
			})
		}
	}
	start(7, 20)
	start(8, 5)
	workers.Wait()

	if sends["busy"] != 20 || sends["quiet"] != 5 {
		t.Errorf("sends = %v, want 20 of the busy and 5 of the quiet user", sends)
	}
	// 20 sends at 10 per second need 1.9 seconds, 5 sends need 0.4.
	if last["busy"] < 1800*time.Millisecond {
		t.Errorf("20 sends of one user took %v, want at most 10 per second", last["busy"])
	}
	if last["quiet"] > 1500*time.Millisecond {
		t.Errorf("the other user needed %v for 5 sends", last["quiet"])
	}
}
