package handler

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// formFile builds the request of a form with one file of the size that starts like
// a JPEG.
func formFile(t *testing.T, field, name string, size int) (echo.Context, *httptest.ResponseRecorder) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="` + field + `"; filename="` + name + `"`},
		"Content-Type":        {"image/jpeg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(append([]byte("\xFF\xD8\xFF\xE0"), make([]byte, size)...)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set(echo.HeaderContentType, form.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", &service.Claims{UserID: 1, Username: "a1", Role: "admin"})
	return c, rec
}

// Most phone photos are larger than the limit. The user must learn that the size is
// the problem and how large an image can be. Nothing may be stored.
func TestTooLargeImageNamesTheLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	previousMB, previousBytes := helper.MaxAvatarSizeMB, helper.MaxAvatarSizeBytes
	helper.MaxAvatarSizeMB, helper.MaxAvatarSizeBytes = 3, 3<<20
	t.Cleanup(func() { helper.MaxAvatarSizeMB, helper.MaxAvatarSizeBytes = previousMB, previousBytes })

	identity := &model.SystemIdentity{LogoURL: "/uploads/system/logo.webp"}
	uploads := map[string]func(echo.Context) error{
		"avatar": UploadAvatar,
		"logo":   func(c echo.Context) error { return processSystemImage(c, identity, "logo") },
	}
	cases := []struct {
		name, code string
		size       int
		namesLimit bool
	}{
		{"photo.jpg", "FILE_TOO_LARGE", 4 << 20, true},
		{"photo.txt", "INVALID_FILE", 10, false},
	}
	for field, upload := range uploads {
		for _, tc := range cases {
			c, rec := formFile(t, field, tc.name, tc.size)
			if err := upload(c); !errors.Is(err, ErrResponseWritten) {
				t.Errorf("%s %s: error = %v, want a refusal", field, tc.name, err)
			}
			answer := rec.Body.String()
			if rec.Code != http.StatusBadRequest || !strings.Contains(answer, tc.code) || strings.Contains(answer, "3 MB") != tc.namesLimit {
				t.Errorf("%s %s: %d %s, want 400 %s", field, tc.name, rec.Code, answer, tc.code)
			}
		}
	}
	if identity.LogoURL != "/uploads/system/logo.webp" {
		t.Errorf("logo = %q, want it unchanged", identity.LogoURL)
	}
}
