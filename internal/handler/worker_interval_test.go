package handler

import (
	"net/http"
	"testing"

	"charon/database"
)

// The worker ignores a maximum below the minimum and sends at a fixed pace, which looks
// like a machine. 0 stands for no maximum.
func TestMaximumIntervalIsNotBelowTheMinimum(t *testing.T) {
	useAuditData(t)
	for name, tc := range map[string]struct {
		changes map[string]any
		status  int
	}{
		"below":             {map[string]any{"interval_min_seconds": 60, "interval_max_seconds": 30}, http.StatusBadRequest},
		"below, old name":   {map[string]any{"interval_seconds": 60, "interval_max_seconds": 30}, http.StatusBadRequest},
		"below the default": {map[string]any{"interval_max_seconds": 5}, http.StatusBadRequest},
		"negative":          {map[string]any{"interval_max_seconds": -1}, http.StatusBadRequest},
		"none":              {map[string]any{"interval_min_seconds": 60, "interval_max_seconds": 0}, http.StatusCreated},
		"equal":             {map[string]any{"interval_min_seconds": 60, "interval_max_seconds": 60}, http.StatusCreated},
		"above":             {map[string]any{"interval_min_seconds": 60, "interval_max_seconds": 61}, http.StatusCreated},
	} {
		tc.changes["worker_name"] = name
		if rec := createWorker(t, tc.changes); rec.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.status)
		}
		var stored bool
		if err := database.AppDB.QueryRow(`SELECT EXISTS (SELECT FROM outbox_worker_config WHERE worker_name = $1)`, name).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != (tc.status == http.StatusCreated) {
			t.Errorf("%s: stored = %v", name, stored)
		}
	}
}
