package handler

import (
	"net/http"
	"strings"
	"testing"

	"charon/database"

	"github.com/labstack/echo/v4"
)

// A client that reads a list fails on null, which has no length.
func TestEmptyListIsAnArray(t *testing.T) {
	useAuditData(t)
	useDatabases(t, database.AppDB, database.AppDB)
	for name, handle := range map[string]echo.HandlerFunc{
		"worker configs": GetWorkerConfigs, "circles": GetAvailableCircles, "applications": GetAvailableApplications,
	} {
		rec := auditCall{handle: handle}.send(t, true, "test")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"data":[]`) {
			t.Errorf("%s: %d %s, want an empty array", name, rec.Code, rec.Body)
		}
	}
}
