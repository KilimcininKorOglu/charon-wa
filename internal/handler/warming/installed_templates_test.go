package warming

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
)

type editedTemplate struct {
	ID        int             `json:"-"`
	Category  string          `json:"category"`
	Name      string          `json:"name"`
	Structure json.RawMessage `json:"structure"`
}

// storedTemplates returns every template that holds a list of lines.
func storedTemplates(t *testing.T) []editedTemplate {
	t.Helper()
	rows, err := database.AppDB.Query(`SELECT id, category, name, structure FROM warming_templates WHERE jsonb_typeof(structure) = 'array'`)
	if err != nil {
		t.Fatal(err)
	}
	var templates []editedTemplate
	for rows.Next() {
		var one editedTemplate
		if err := rows.Scan(&one.ID, &one.Category, &one.Name, &one.Structure); err != nil {
			t.Fatal(err)
		}
		templates = append(templates, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	return templates
}

// The Warming page sends the stored lines back with every edit, so the lines that
// Charon installs must pass its own check, also those of an older version.
func TestInstalledTemplatesCanBeEdited(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `INSERT INTO warming_templates (category, name, structure) VALUES
		('c', 'old', '[{"actorRole":"ACTOR_A","messageOptions":["one"]},{"actorRole":"ACTOR_B","messageType":"ANSWER","messageOptions":["two"]}]'), ('c', 'odd', '{"no":"list"}')`)
	helper.InitCustomSchema()

	templates := storedTemplates(t)
	if len(templates) != 4 {
		t.Fatalf("%d templates, want the 3 installed ones and the old one", len(templates))
	}
	for _, one := range templates {
		body, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		if status, answer := callTemplate(t, UpdateWarmingTemplate, strconv.Itoa(one.ID), string(body), 1, "admin"); status != http.StatusOK {
			t.Errorf("%s: %d %s", one.Name, status, answer)
		}
	}

	var old string
	if err := database.AppDB.QueryRow(`SELECT structure->0->>'messageOptions' || (structure->1->>'messageType') FROM warming_templates WHERE name = 'old'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old != `["one"]ANSWER` {
		t.Errorf("old lines = %s, want their order and values", old)
	}
}
