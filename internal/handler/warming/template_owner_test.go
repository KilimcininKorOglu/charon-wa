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

	"github.com/labstack/echo/v4"
)

// generateLines asks for lines of the category as the user.
func generateLines(t *testing.T, category string, userID int64, role string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"lineCount":3,"category":"`+category+`"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("scriptId")
	c.SetParamValues("5")
	c.Set("user_id", userID)
	c.Set("role", role)
	if err := GenerateWarmingScriptLines(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

func storedLines(t *testing.T) int {
	t.Helper()
	var n int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM warming_script_lines`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A template holds message texts. A user must neither read those of another user
// through the generation nor send them, and an admin sees every template.
func TestLinesComeOnlyFromReadableTemplates(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		DELETE FROM warming_templates;
		INSERT INTO users (id, username, email, password_hash, role) VALUES
			(1, 'admin', '1@example.com', 'x', 'admin'), (2, 'user', '2@example.com', 'x', 'user'), (3, 'other', '3@example.com', 'x', 'user');
		INSERT INTO warming_scripts (id, title, category, created_by) VALUES (5, 's', 'casual', 2);
		INSERT INTO warming_templates (category, name, created_by, structure) VALUES
			('private', 'a', 3, '[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["foreign"]}]'),
			('mixed', 'b', 3, '[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["foreign"]}]'),
			('mixed', 'c', 2, '[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["own"]}]'),
			('mixed', 'd', NULL, '[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["shared"]}]'),
			('mixed', 'e', 2, '[]'), ('mixed', 'f', NULL, 'null');`)

	if rec := generateLines(t, "private", 2, "user"); rec.Code != http.StatusBadRequest || storedLines(t) != 0 {
		t.Errorf("foreign template: %d %s with %d lines, want 400 and no line", rec.Code, rec.Body, storedLines(t))
	}
	// The choice is random, so a wrong template would show up within 40 attempts.
	for range 40 {
		rec := generateLines(t, "mixed", 2, "user")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "foreign") {
			t.Fatalf("own and shared templates: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := generateLines(t, "private", 1, "admin"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "foreign") {
		t.Errorf("admin: %d %s, want lines of every template", rec.Code, rec.Body)
	}
}

// A template without lines cannot fill a script.
func TestTemplateWithoutLinesIsRefused(t *testing.T) {
	seedInvalidInput(t)
	for _, structure := range []string{"[]", "null"} {
		body := `{"category":"c","name":"new","structure":` + structure + `}`
		requireInvalid(t, invalidCase{CreateWarmingTemplate, "", body, false, 400, "structure"})
		requireInvalid(t, invalidCase{UpdateWarmingTemplate, "900", body, false, 400, "structure"})
	}
}
