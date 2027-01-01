package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// An operator sets UPLOAD_DIR to keep the uploads on a volume. The server must read the
// files from there, not from the working directory.
func TestUploadsAreServedFromTheConfiguredDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	volume := filepath.Join(t.TempDir(), "volume")
	t.Setenv("UPLOAD_DIR", volume)
	helper.InitUploadConfig()
	t.Cleanup(func() {
		if err := os.Setenv("UPLOAD_DIR", "./uploads"); err != nil {
			t.Error(err)
		}
		helper.InitUploadConfig()
	})
	for path, content := range map[string]string{
		filepath.Join(volume, "system", "logo.webp"): "new", "uploads/system/logo.webp": "old", "uploads/system/other.webp": "old",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	e := echo.New()
	registerUploads(e)
	if rec := serveGet(e, "/uploads/system/logo.webp", nil); rec.Code != http.StatusOK || rec.Body.String() != "new" {
		t.Errorf("logo = %d %q, want the file of the volume", rec.Code, rec.Body)
	}
	if rec := serveGet(e, "/uploads/system/other.webp", nil); rec.Code != http.StatusNotFound {
		t.Errorf("file outside the volume: status = %d, want 404", rec.Code)
	}
}
