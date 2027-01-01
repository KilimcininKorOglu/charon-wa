package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// A URL that gives no file is a mistake of the client, which can correct it only with
// the reason. The answer must not tell what an internal address looks like.
func TestUnusableMediaURLIsAClientError(t *testing.T) {
	for _, url := range []string{"http://127.0.0.1:9/private", "ftp://example.com/a.pdf", "not a url"} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)
		reservation := helper.ReserveMedia(7)
		_, _, _, err := downloadRemoteMedia(c, reservation, url, "document")
		reservation.Release()
		if !errors.Is(err, ErrResponseWritten) {
			t.Errorf("%s: error = %v, want a written refusal", url, err)
		}
		body := rec.Body.String()
		if rec.Code != http.StatusBadRequest || !strings.Contains(body, "The media URL is not allowed") || strings.Contains(body, "127.0.0.1") {
			t.Errorf("%s: %d %s, want 400 with the reason", url, rec.Code, body)
		}
	}
}
