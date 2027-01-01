package main

import (
	"net/http"
	"testing"
)

// The server must let a document of the configured size through to the handler, with
// the other parts of its form. The request has no login, so an accepted body gets the
// 401 of the next check.
func TestUploadLimitFollowsTheMediaSettings(t *testing.T) {
	for setting, size := range map[string]int{"": 100 << 20, "200": 200 << 20} {
		t.Run("limit "+setting, func(t *testing.T) {
			t.Setenv("MAX_FILE_SIZE_DOCUMENT_MB", setting)
			e := newLimitedServer(t)
			for length, want := range map[int]int{
				size + 1000:    http.StatusUnauthorized,
				size + 2<<20:   http.StatusRequestEntityTooLarge,
				10 * size:      http.StatusRequestEntityTooLarge,
				1000:           http.StatusUnauthorized,
				size - 3000000: http.StatusUnauthorized,
			} {
				if got, _ := sendJSON(e, http.MethodPost, "/api/send/a/media", 10, length); got != want {
					t.Errorf("body of %d bytes: status = %d, want %d", length, got, want)
				}
			}
		})
	}
}
