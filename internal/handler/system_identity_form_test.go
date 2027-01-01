package handler

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// sendIdentity sends the form of the System page with the texts and one square picture
// for each name, whose value is its width, and returns the status.
func sendIdentity(t *testing.T, texts map[string]string, pictures map[string]int) int {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	var errs []error
	for name, value := range texts {
		errs = append(errs, form.WriteField(name, value))
	}
	for name, width := range pictures {
		part, err := form.CreatePart(map[string][]string{
			"Content-Disposition": {`form-data; name="` + name + `"; filename="a.png"`}, "Content-Type": {"image/png"},
		})
		if err != nil {
			t.Fatal(err)
		}
		errs = append(errs, png.Encode(part, image.NewRGBA(image.Rect(0, 0, width, width))))
	}
	if err := errors.Join(append(errs, form.Close())...); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set(echo.HeaderContentType, form.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_claims", &service.Claims{UserID: 1, Username: "a", Role: "admin"})
	if err := UpdateSystemIdentityFull(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

func storedIdentity(t *testing.T) model.SystemIdentity {
	t.Helper()
	identity, err := model.GetSystemIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return *identity
}

// An admin who gets an error believes that nothing changed. A favicon that is too
// small must therefore not let the new logo through.
func TestRefusedIdentityFormKeepsTheImages(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin')`)
	t.Chdir(t.TempDir())
	if status := sendIdentity(t, map[string]string{"company_name": "Example"}, map[string]int{"logo": 200}); status != http.StatusOK {
		t.Fatalf("first form: status = %d", status)
	}
	before, identity := storedFile(t, "/uploads/system/logo.webp"), storedIdentity(t)

	if status := sendIdentity(t, map[string]string{"company_name": "Other"}, map[string]int{"logo": 300, "ico": 32}); status != http.StatusBadRequest {
		t.Errorf("small favicon: status = %d, want 400", status)
	}
	if !bytes.Equal(before, storedFile(t, "/uploads/system/logo.webp")) {
		t.Error("the refused form replaced the logo")
	}
	if got := storedIdentity(t); got != identity {
		t.Errorf("identity = %+v, want %+v", got, identity)
	}
	files, err := os.ReadDir("uploads/system")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Errorf("files = %v, want only the logo", files)
	}
}
