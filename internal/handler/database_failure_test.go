package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// checkStatusForID calls the handler as user 7 with the ID in the path.
func checkStatusForID(t *testing.T, name string, handle echo.HandlerFunc, id string, want int) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	c.Set("user_claims", &service.Claims{UserID: 7, Role: "user"})
	c.SetParamNames("id")
	c.SetParamValues(id)
	if err := handle(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	if rec.Code != want {
		t.Errorf("%s %s: status = %d, want %d", name, id, rec.Code, want)
	}
}

// useDatabases replaces both pools until the test ends.
func useDatabases(t *testing.T, app, outbox *sql.DB) {
	t.Helper()
	previousApp, previousOutbox := database.AppDB, database.OutboxDB
	database.AppDB, database.OutboxDB = app, outbox
	t.Cleanup(func() { database.AppDB, database.OutboxDB = previousApp, previousOutbox })
}

// closeDatabases makes every query fail until the test ends.
func closeDatabases(t *testing.T) {
	t.Helper()
	closed, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	useDatabases(t, closed, closed)
}

// A client that gets 404 for its message queues it again, and a user who gets 404
// for a key believes that it is gone. Only a record that is missing, or that belongs
// to somebody else, may answer 404.
func TestDatabaseFailureIsNotAMissingRecord(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'user');
		INSERT INTO outbox (id_outbox, destination, messages, client_id) VALUES (1, '905550000000', 'm', 7), (2, '905550000000', 'm', 8);
		INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix) VALUES (1, 7, 'k', 'h1', 'hwa_1'), (2, 8, 'k', 'h2', 'hwa_2')`)
	useDatabases(t, database.AppDB, database.AppDB)
	handlers := map[string]echo.HandlerFunc{"message": GetOutboxStatus, "API key": DeleteAPIKey}

	for name, handle := range handlers {
		for id, want := range map[string]int{"1": http.StatusOK, "2": http.StatusNotFound, "99": http.StatusNotFound} {
			checkStatusForID(t, name, handle, id, want)
		}
	}

	closeDatabases(t)
	for name, handle := range handlers {
		checkStatusForID(t, name+" without a database", handle, "1", http.StatusInternalServerError)
	}
}
