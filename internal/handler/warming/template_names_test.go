package warming

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"
	"charon/internal/helper"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

const oneLine = `[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["hi"]}]`

// callTemplate sends the body to a template route and returns the status.
func callTemplate(t *testing.T, handle echo.HandlerFunc, id, body string, userID int64, role string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	c.Set("user_id", userID)
	c.Set("role", role)
	if err := handle(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code, rec.Body.String()
}

func seedTemplateUsers(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES
		(1, 'admin', '1@example.com', 'x', 'admin'), (2, 'a', '2@example.com', 'x', 'user'), (3, 'b', '3@example.com', 'x', 'user')`)
}

// A template is private. Its name must not block another user, who could neither see
// nor find the reason, and must not tell them that it exists.
func TestTemplateNameBelongsToItsOwner(t *testing.T) {
	seedTemplateUsers(t)
	// The constraint of older versions must go at the update.
	dbtest.MustExec(t, `DROP INDEX IF EXISTS unique_category_name_per_owner;
		ALTER TABLE warming_templates DROP CONSTRAINT IF EXISTS unique_category_name, ADD CONSTRAINT unique_category_name UNIQUE (category, name)`)
	helper.InitCustomSchema()
	body := `{"category":"casual","name":"Greeting","structure":` + oneLine + `}`

	for _, step := range []struct {
		name string
		user int64
		ok   bool
	}{{"first user", 2, true}, {"second user", 3, true}, {"first user again", 2, false}} {
		status, answer := callTemplate(t, CreateWarmingTemplate, "", body, step.user, "user")
		if step.ok != (status < 300) || !step.ok && status != http.StatusConflict {
			t.Errorf("%s: %d %s", step.name, status, answer)
		}
	}
	var n int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM warming_templates WHERE name = 'Greeting'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("%d templates (%v), want one of each user", n, err)
	}
}

// The templates of a deleted user go to the admin. A name that the admin already has
// must not stop the deletion.
func TestDeletedUserWithATemplateNameOfTheAdmin(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `INSERT INTO warming_templates (category, name, created_by, structure) VALUES
		('c', 'same', 1, '[1]'), ('c', 'same', 2, '[2]'), ('c', 'other', 2, '[3]')`)
	if err := model.AdminDeleteUserAtomic(2, 1); err != nil {
		t.Fatal(err)
	}
	var names string
	if err := database.AppDB.QueryRow(`SELECT string_agg(name || structure::text, '|' ORDER BY structure::text) FROM warming_templates WHERE created_by = 1`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "same[1]|same (user 2)[2]|other[3]" {
		t.Errorf("templates of the admin = %s", names)
	}
}
