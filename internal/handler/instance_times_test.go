package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// A client cannot tell the year 1 from a real time. A time that does not exist is null,
// as for the warming rooms.
func TestMissingInstanceTimeIsNull(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, connected_at) VALUES ('new', NULL), ('used', '2026-12-01 10:30:00')`)

	listAll := func(c echo.Context) error {
		c.QueryParams().Set("all", "true")
		return GetAllInstances(c)
	}
	rec := auditCall{handle: listAll}.send(t, true, "test")
	var answer struct {
		Data struct {
			Instances []map[string]any `json:"instances"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || len(answer.Data.Instances) != 2 {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	for _, instance := range answer.Data.Instances {
		for _, name := range []string{"qrExpiresAt", "connectedAt", "disconnectedAt", "lastSeen"} {
			want := "<nil>"
			if instance["instanceId"] == "used" && name == "connectedAt" {
				want = "2026-12-01T10:30:00"
			}
			value, listed := instance[name]
			if !listed || !strings.HasPrefix(fmt.Sprint(value), want) {
				t.Errorf("%s: %s = %v, in the answer = %v, want %s", instance["instanceId"], name, value, listed, want)
			}
		}
	}
}
