package handler

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// lateBody is a request body that arrives only after another request ran.
type lateBody struct {
	io.Reader
	before func()
}

func (b lateBody) Read(p []byte) (int, error) {
	b.before()
	return b.Reader.Read(p)
}

// sendSlowly sends the body as an admin and runs other before the first byte arrives.
func sendSlowly(t *testing.T, handle echo.HandlerFunc, contentType, body, id string, other func()) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", lateBody{strings.NewReader(body), sync.OnceFunc(other)})
	req.Header.Set(echo.HeaderContentType, contentType)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	c.Set("user_claims", &service.Claims{UserID: 1, Username: "admin", Role: "admin"})
	if err := handle(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

type configOptions struct {
	enabled, allowMedia bool
	secret              string
}

func storedOptions(t *testing.T, id int) configOptions {
	t.Helper()
	var stored configOptions
	if err := database.AppDB.QueryRow(`SELECT enabled, allow_media, COALESCE(webhook_secret, '') FROM outbox_worker_config WHERE id = $1`, id).
		Scan(&stored.enabled, &stored.allowMedia, &stored.secret); err != nil {
		t.Fatal(err)
	}
	return stored
}

// A user stops a campaign while an update of the same config runs that says nothing
// about its state. The worker must stay stopped. The same holds for the other fields
// that an update can omit.
func TestUpdateKeepsAChangeThatRunsMeanwhile(t *testing.T) {
	useAuditData(t)
	const id = 50
	dbtest.MustExec(t, `INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application, enabled, allow_media) VALUES ($1, 1, 'w', 'sales', '*', true, false)`, id)
	send := func(handle echo.HandlerFunc, body string, other func()) {
		t.Helper()
		if status := sendSlowly(t, handle, echo.MIMEApplicationJSON, body, strconv.Itoa(id), other); status != http.StatusOK {
			t.Fatalf("%s: status = %d", body, status)
		}
	}
	const required = `{"worker_name":"w","circle":"renamed","application":"*"`

	send(UpdateWorkerConfig, required+`}`, func() {
		send(UpdateWorkerConfig, required+`,"allow_media":true,"webhook_secret":"new"}`, func() {})
		send(ToggleWorkerConfig, `{"enabled":false}`, func() {})
	})
	if got, want := storedOptions(t, id), (configOptions{false, true, "new"}); got != want {
		t.Errorf("stored = %+v, want the values of the other requests %+v", got, want)
	}

	send(UpdateWorkerConfig, required+`,"enabled":true,"allow_media":false,"webhook_secret":""}`, func() {})
	if got, want := storedOptions(t, id), (configOptions{true, false, ""}); got != want {
		t.Errorf("stored = %+v, want the values of the request %+v", got, want)
	}
}

// The first identity creates its row to lock it. When the logo cannot be stored, neither
// the row nor the texts of the form may stay.
func TestFailedFirstIdentityStoresNothing(t *testing.T) {
	useAuditData(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("uploads", []byte("a file, so no directory can be created"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status := sendIdentity(t, map[string]string{"company_name": "New"}, map[string]int{"ico": 200}); status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", status)
	}
	var rows int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM system_settings WHERE key = 'system_identity'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("%d stored identities, want none", rows)
	}
}

// Two admins save the identity at the same time. Each form changes only its own fields,
// also when one of them uploads a large logo.
func TestIdentityKeepsAChangeThatRunsMeanwhile(t *testing.T) {
	useAuditData(t)
	t.Chdir(t.TempDir())
	if status := sendIdentity(t, map[string]string{"company_name": "Old", "company_phone": "Old"}, nil); status != http.StatusOK {
		t.Fatalf("first identity: status = %d", status)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := errors.Join(form.WriteField("company_name", "New"), form.Close()); err != nil {
		t.Fatal(err)
	}
	status := sendSlowly(t, UpdateSystemIdentityFull, form.FormDataContentType(), body.String(), "", func() {
		if status := sendIdentity(t, map[string]string{"company_phone": "New"}, map[string]int{"ico": 200}); status != http.StatusOK {
			t.Errorf("other identity: status = %d", status)
		}
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if got := storedIdentity(t); got.CompanyName != "New" || got.CompanyPhone != "New" || got.IcoURL == "" {
		t.Errorf("identity = %+v, want both changes and the favicon", got)
	}
}
