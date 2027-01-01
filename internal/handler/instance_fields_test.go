package handler

import (
	"encoding/json"
	"testing"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

// Charon never learns these values. A client would read "battery 0 %" as a real state.
func TestInstanceListHoldsNoUnknownValues(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id) VALUES ('a')`)
	rec := auditCall{handle: func(c echo.Context) error {
		c.QueryParams().Set("all", "true")
		return GetAllInstances(c)
	}}.send(t, true, "test")
	var answer struct {
		Data struct {
			Instances []map[string]any `json:"instances"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || len(answer.Data.Instances) != 1 {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	for _, name := range []string{"name", "profilePicture", "about", "platform", "batteryLevel", "batteryCharging"} {
		if value, listed := answer.Data.Instances[0][name]; listed {
			t.Errorf("%s = %v, want no such field", name, value)
		}
	}
}
