package warming

import (
	"strings"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// A client that reads a list fails on null, which has no length.
func TestEmptyWarmingListIsAnArray(t *testing.T) {
	seedTemplateUsers(t)
	dbtest.MustExec(t, `DELETE FROM warming_rooms; DELETE FROM warming_scripts; DELETE FROM warming_templates`)
	for name, list := range map[string]echo.HandlerFunc{
		"rooms": GetAllWarmingRooms, "scripts": GetAllWarmingScripts, "templates": GetAllWarmingTemplates,
	} {
		if body := readAs(t, list, 2, "user"); !strings.Contains(body, `"`+name+`":[]`) {
			t.Errorf("%s: %s, want an empty array", name, body)
		}
	}
}
