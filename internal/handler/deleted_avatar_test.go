package handler

import (
	"errors"
	"net/http"
	"os"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/helper"
)

// The address of an avatar is public and easy to guess, so the photo of a person must
// go with the account. A refused deletion and other users keep theirs.
func TestDeletedUserLeavesNoAvatar(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
		(1, 'a', '1@example.com', 'x', 'admin', true), (2, 'b', '2@example.com', 'x', 'user', true), (22, 'c', '3@example.com', 'x', 'user', true)`)
	t.Chdir(t.TempDir())
	for _, id := range []int64{1, 2, 22} {
		if err := os.MkdirAll(helper.GetUserUploadDir(id), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := helper.WriteFileAtomic(helper.GetUserAvatarPath(id), []byte("photo")); err != nil {
			t.Fatal(err)
		}
	}

	if status := adminCall(DeleteUser, 1, 1, ""); status != http.StatusBadRequest {
		t.Errorf("own account: status = %d, want 400", status)
	}
	if status := adminCall(DeleteUser, 1, 2, ""); status != http.StatusOK {
		t.Errorf("other account: status = %d, want 200", status)
	}
	for id, want := range map[int64]bool{1: true, 2: false, 22: true} {
		_, err := os.Stat(helper.GetUserAvatarPath(id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if exists := err == nil; exists != want {
			t.Errorf("avatar of user %d exists = %v, want %v", id, exists, want)
		}
	}
}
