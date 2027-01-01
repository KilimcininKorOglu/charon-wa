package handler

import (
	"fmt"
	"net/http"
	"testing"

	"charon/database"
)

// checkApplications expects that the query counts two names, both without outer spaces.
func checkApplications(t *testing.T, query string) {
	t.Helper()
	var all, trimmed int
	if err := database.AppDB.QueryRow(query).Scan(&all, &trimmed); err != nil {
		t.Fatal(err)
	}
	if all != 2 || trimmed != 2 {
		t.Errorf("%d names are stored, %d of them trimmed, want 2", all, trimmed)
	}
}

// A worker config separates its applications with commas and removes the spaces around
// them. A message whose name no config can match would wait forever.
func TestApplicationNameMatchesAWorkerConfig(t *testing.T) {
	names := map[string]int{"marketing ": http.StatusCreated, " my shop\t": http.StatusCreated, "Orders, EU": http.StatusBadRequest}
	for mode, batch := range map[string]bool{"single": false, "batch": true} {
		t.Run(mode, func(t *testing.T) {
			useOutbox(t)
			for name, want := range names {
				if rec := enqueue(t, batch, enqueueRequest{Destination: "+919000000000", Message: "m", Application: name}); rec.Code != want {
					t.Errorf("%q: answer = %d %s, want %d", name, rec.Code, rec.Body, want)
				}
			}
			checkApplications(t, `SELECT COUNT(*), COUNT(*) FILTER (WHERE application IN ('marketing', 'my shop')) FROM outbox`)
		})
	}

	t.Run("API key", func(t *testing.T) {
		useAuditData(t)
		for name, want := range names {
			call := auditCall{handle: CreateAPIKey, body: fmt.Sprintf(`{"name":"k","application":%q}`, name)}
			if rec := call.send(t, true, "test"); rec.Code != want {
				t.Errorf("%q: answer = %d %s, want %d", name, rec.Code, rec.Body, want)
			}
		}
		checkApplications(t, `SELECT COUNT(application), COUNT(*) FILTER (WHERE application IN ('marketing', 'my shop')) FROM api_keys`)
	})
}
