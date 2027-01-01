package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// createConfig sends a new worker config and returns the status of the answer.
func createConfig(t *testing.T, claims *service.Claims, name string) int {
	t.Helper()
	body := fmt.Sprintf(`{"worker_name":"%s","circle":"sales","application":"*"}`, name)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", claims)
	if err := CreateWorkerConfig(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Errorf("%s: %v", name, err)
	}
	return rec.Code
}

func countConfigs(t *testing.T, userID int) int {
	t.Helper()
	var count int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM outbox_worker_config WHERE user_id = $1`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// Each enabled config runs a loop in the worker that all users share. Requests that
// arrive together must not pass the limit, and one user must not stop another.
func TestWorkerConfigsOfAUserAreLimited(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES
			(1, 'a', 'a@example.com', 'x', 'admin'), (7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, circle) VALUES ('i', 'sales');
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'i'), (8, 'i');
		INSERT INTO outbox_worker_config (user_id, worker_name, circle, application)
			SELECT u, 'w' || n, 'sales', '*' FROM generate_series(1, 48) n, (VALUES (1), (7)) AS owner(u);
		INSERT INTO outbox_worker_config (user_id, worker_name, circle, application) VALUES (1, 'w49', 'sales', '*'), (1, 'w50', 'sales', '*')`)
	user := &service.Claims{UserID: 7, Role: "user"}

	var requests sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		requests.Go(func() { statuses[i] = createConfig(t, user, fmt.Sprintf("new%d", i)) })
	}
	requests.Wait()

	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	if counts[http.StatusCreated] != 2 || counts[http.StatusTooManyRequests] != 6 || countConfigs(t, 7) != 50 {
		t.Errorf("answers = %v and %d configs, want 2 created, 6 refused and 50 configs", counts, countConfigs(t, 7))
	}
	if status := createConfig(t, &service.Claims{UserID: 8, Role: "user"}, "w"); status != http.StatusCreated {
		t.Errorf("another user: status = %d, want 201", status)
	}
	if status := createConfig(t, &service.Claims{UserID: 1, Role: "admin"}, "w51"); status != http.StatusCreated {
		t.Errorf("admin: status = %d, want 201", status)
	}
}
