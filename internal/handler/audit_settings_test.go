package handler

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"charon/config"
	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// deleteUpload calls DeleteFile for a path.
func deleteUpload(path string) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.QueryParams().Set("path", path)
		return DeleteFile(c)
	}
}

// A wrong phone region sends messages to other people, and a deleted file is gone, so the
// operator must find out who did it. A refused request changed nothing and leaves no entry.
func TestPhoneRegionAndFileDeletionAreAudited(t *testing.T) {
	useAuditData(t)
	region, uploads := config.PhoneRegion(), helper.UploadDir
	t.Cleanup(func() { config.SetPhoneRegion(region); helper.UploadDir = uploads })
	helper.UploadDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(helper.UploadDir, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		call   auditCall
		status int
	}{
		{auditCall{handle: UpdatePhoneConfigHandler, body: `{"default_region":"XX"}`}, http.StatusBadRequest},
		{auditCall{handle: deleteUpload("missing.txt")}, http.StatusNotFound},
		{auditCall{handle: deleteUpload("../a.txt")}, http.StatusForbidden},
		{auditCall{handle: UpdatePhoneConfigHandler, body: `{"default_region":"de"}`}, http.StatusOK},
		{auditCall{handle: deleteUpload("./a.txt")}, http.StatusOK},
	} {
		if rec := step.call.send(t, true, "test"); rec.Code != step.status {
			t.Fatalf("answer = %d %s, want %d", rec.Code, rec.Body, step.status)
		}
	}
	admin := sql.NullInt64{Int64: 1, Valid: true}
	want := []auditRow{
		{admin, "system.phone_update", "phone", `{"default_region": "DE"}`, "192.0.2.1"},
		{admin, "file.delete", "a.txt", "", "192.0.2.1"},
	}
	if rows := auditRows(t); !slices.Equal(rows, want) {
		t.Errorf("entries = %+v, want %+v", rows, want)
	}
}
