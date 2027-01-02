package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// enqueue sends messages as user 7, as a batch or as one message.
func enqueue(t *testing.T, batch bool, messages ...enqueueRequest) *httptest.ResponseRecorder {
	t.Helper()
	handle, payload := EnqueueOutbox, any(messages[0])
	if batch {
		handle, payload = EnqueueOutboxBatch, enqueueBatchRequest{Messages: messages}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", &service.Claims{UserID: 7, Role: "user"})
	if err := handle(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

func useOutbox(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user')`)
}

// A signed download URL of an object store has far more than 255 characters. The
// other fields hold 100 characters, whatever their size in bytes.
func TestLongFileURLIsQueued(t *testing.T) {
	url := "https://example.com/a.pdf?signature=" + strings.Repeat("s", 2000)
	name := strings.Repeat("ş", 100)
	for mode, batch := range map[string]bool{"single": false, "batch": true} {
		t.Run(mode, func(t *testing.T) {
			useOutbox(t)
			rec := enqueue(t, batch, enqueueRequest{Destination: "+905550000000", Message: "m", File: url, TableID: name, Application: name})
			if rec.Code != http.StatusCreated {
				t.Fatalf("answer = %d %s", rec.Code, rec.Body)
			}
			var file, tableID string
			if err := database.OutboxDB.QueryRow(`SELECT file, table_id FROM outbox`).Scan(&file, &tableID); err != nil {
				t.Fatal(err)
			}
			if file != url || tableID != name {
				t.Errorf("stored file = %q, table_id = %q", file, tableID)
			}
		})
	}
}

// A client can correct its request only when the answer names the field and, in a
// batch, the message. Nothing of a refused request goes into the queue.
func TestTooLongFieldIsNamed(t *testing.T) {
	long := strings.Repeat("x", 101)
	good := enqueueRequest{Destination: "+905550000000", Message: "m"}
	for field, change := range map[string]func(*enqueueRequest){
		"destination": func(r *enqueueRequest) { r.Destination = long },
		"application": func(r *enqueueRequest) { r.Application = long },
		"table_id":    func(r *enqueueRequest) { r.TableID = long },
		"file":        func(r *enqueueRequest) { r.File = strings.Repeat("x", 8193) },
		"Message":     func(r *enqueueRequest) { r.Message = "" },
	} {
		t.Run(field, func(t *testing.T) {
			useOutbox(t)
			bad := good
			change(&bad)
			requireRefusal(t, enqueue(t, false, bad), field)
			requireRefusal(t, enqueue(t, true, good, bad), field, "message index 1")
		})
	}
}

// requireRefusal expects a 400 whose message has every text, and an empty queue.
func requireRefusal(t *testing.T, rec *httptest.ResponseRecorder, texts ...string) {
	t.Helper()
	var answer struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	for _, text := range texts {
		if !strings.Contains(answer.Message, text) {
			t.Errorf("message = %q, want it to name %q", answer.Message, text)
		}
	}
	var stored int
	if err := database.OutboxDB.QueryRow(`SELECT COUNT(*) FROM outbox`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Errorf("%d messages stored after the refusal", stored)
	}
}

// An installation from before has a limited column with messages in it.
func TestStartExpandsTheFileColumn(t *testing.T) {
	useOutbox(t)
	dbtest.MustExec(t, `ALTER TABLE outbox ALTER COLUMN file TYPE VARCHAR(255)`)
	dbtest.MustExec(t, `INSERT INTO outbox (destination, messages, file) VALUES ('1', 'm', 'https://example.com/old')`)

	helper.InitCustomSchema()

	long := "https://example.com/" + strings.Repeat("x", 1000)
	dbtest.MustExec(t, `INSERT INTO outbox (destination, messages, file) VALUES ('2', 'm', $1)`, long)
	var old string
	if err := database.OutboxDB.QueryRow(`SELECT file FROM outbox WHERE destination = '1'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old != "https://example.com/old" {
		t.Errorf("file of the old message = %q", old)
	}
}
