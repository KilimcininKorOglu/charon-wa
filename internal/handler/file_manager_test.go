package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// The first upload creates the upload directory. Until then the file manager is empty,
// and that is no error. A directory that an admin names must still exist.
func TestFileManagerIsEmptyBeforeTheFirstUpload(t *testing.T) {
	uploads := helper.UploadDir
	t.Cleanup(func() { helper.UploadDir = uploads })
	helper.UploadDir = filepath.Join(t.TempDir(), "uploads")

	for path, want := range map[string]int{
		"":               http.StatusOK,
		".":              http.StatusOK,
		"missing":        http.StatusNotFound,
		"../uploads-old": http.StatusForbidden,
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/files?path="+url.QueryEscape(path), nil), rec)
		if err := ListFiles(c); err != nil && want == http.StatusOK {
			t.Errorf("path %q: %v", path, err)
		}
		if rec.Code != want {
			t.Errorf("path %q: status = %d, want %d", path, rec.Code, want)
		}
		if want == http.StatusOK && !strings.Contains(rec.Body.String(), `"data":[]`) {
			t.Errorf("path %q: answer = %s, want an empty list", path, rec.Body)
		}
	}
}
