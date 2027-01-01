package handler

import (
	"bytes"
	"errors"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// uploadedNames returns the files of a directory in the upload directory.
func uploadedNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// An operator sets UPLOAD_DIR to keep the uploads on a volume. A file that goes to
// another place is lost with the container.
func TestEveryUploadGoesToTheConfiguredDirectory(t *testing.T) {
	useAuditData(t)
	t.Chdir(t.TempDir())
	volume := filepath.Join(t.TempDir(), "volume")
	upload, avatars, system := helper.UploadDir, helper.AvatarDir, helper.SystemDir
	t.Cleanup(func() { helper.UploadDir, helper.AvatarDir, helper.SystemDir = upload, avatars, system })
	t.Setenv("UPLOAD_DIR", volume)
	helper.InitUploadConfig()

	if status := sendIdentity(t, nil, map[string]int{"logo": 200}); status != http.StatusOK {
		t.Fatalf("logo: status = %d", status)
	}
	c, rec := imageUpload(t, "avatar", color.White)
	if err := UploadAvatar(c); err != nil {
		t.Fatalf("avatar: %v %s", err, rec.Body)
	}
	if names := uploadedNames(t, filepath.Join(volume, "system")); !slices.Equal(names, []string{"logo.webp"}) {
		t.Errorf("system files = %q, want the logo", names)
	}
	if names := uploadedNames(t, filepath.Join(volume, "avatars", "1")); !slices.Equal(names, []string{"avatar.webp"}) {
		t.Errorf("avatar files = %q, want the avatar", names)
	}
	if _, err := os.Stat("uploads"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the working directory holds uploads too: %v", err)
	}

	manage := func(handle echo.HandlerFunc, path string) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.QueryParams().Set("path", path)
			return handle(c)
		}
	}
	if rec := (auditCall{handle: manage(ListFiles, "system")}).send(t, true, "test"); !bytes.Contains(rec.Body.Bytes(), []byte("logo.webp")) {
		t.Errorf("the file manager does not list the logo: %d %s", rec.Code, rec.Body)
	}
	if rec := (auditCall{handle: manage(DeleteFile, "system/logo.webp")}).send(t, true, "test"); rec.Code != http.StatusOK {
		t.Errorf("deletion: status = %d, want 200", rec.Code)
	}
	if names := uploadedNames(t, filepath.Join(volume, "system")); len(names) != 0 {
		t.Errorf("system files = %q after the deletion, want none", names)
	}
}

// storedAvatar returns the address and the files of the avatar of user 1.
func storedAvatar(t *testing.T) (string, []byte) {
	t.Helper()
	var address string
	if err := database.AppDB.QueryRow(`SELECT COALESCE(avatar_url, '') FROM users WHERE id = 1`).Scan(&address); err != nil {
		t.Fatal(err)
	}
	if names := uploadedNames(t, "uploads/avatars/1"); !slices.Equal(names, []string{"avatar.webp"}) {
		t.Errorf("files = %q, want only the avatar", names)
	}
	return address, storedFile(t, "/uploads/avatars/1/avatar.webp")
}

// The user gets an error and believes that nothing changed. The old avatar must stay.
func TestFailedAvatarUploadKeepsTheOldAvatar(t *testing.T) {
	useAuditData(t)
	t.Chdir(t.TempDir())
	send := func(fill color.Color) int {
		c, rec := imageUpload(t, "avatar", fill)
		if err := UploadAvatar(c); err != nil && !errors.Is(err, ErrResponseWritten) {
			t.Fatal(err)
		}
		return rec.Code
	}
	if status := send(color.White); status != http.StatusOK {
		t.Fatalf("first upload: status = %d", status)
	}
	address, picture := storedAvatar(t)

	dbtest.MustExec(t, `CREATE FUNCTION refuse_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$;
		CREATE TRIGGER refuse_update BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION refuse_update()`)
	if status := send(color.Black); status != http.StatusInternalServerError {
		t.Errorf("failed upload: status = %d, want 500", status)
	}
	if newAddress, newPicture := storedAvatar(t); newAddress != address || !bytes.Equal(newPicture, picture) {
		t.Errorf("the failed upload changed the avatar: address %q, want %q", newAddress, address)
	}

	dbtest.MustExec(t, `DROP TRIGGER refuse_update ON users`)
	if status := send(color.Black); status != http.StatusOK {
		t.Errorf("next upload: status = %d, want 200", status)
	}
	if newAddress, newPicture := storedAvatar(t); newAddress == address || bytes.Equal(newPicture, picture) {
		t.Error("the next upload did not replace the avatar")
	}
}
