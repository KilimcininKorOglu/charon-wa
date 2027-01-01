package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// imageUpload builds the request of a form that holds one picture of the color.
func imageUpload(t *testing.T, field string, fill color.Color) (echo.Context, *httptest.ResponseRecorder) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for i := range 200 * 200 {
		picture.Set(i%200, i/200, fill)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="` + field + `"; filename="picture.png"`},
		"Content-Type":        {"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(part, picture); err != nil {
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

// storedFile reads the file that the web server sends for the address.
func storedFile(t *testing.T, address string) []byte {
	t.Helper()
	path, _, _ := strings.Cut(address, "?")
	data, err := os.ReadFile("." + path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A page loads a picture again only when its address changes. Every new picture
// therefore needs a new address, and the address must lead to that picture.
func checkNewAddress(t *testing.T, upload func(color.Color) string) {
	t.Helper()
	first := upload(color.RGBA{R: 255, A: 255})
	before := storedFile(t, first)
	second := upload(color.RGBA{B: 255, A: 255})
	if first == second {
		t.Errorf("both pictures have the address %q", first)
	}
	if bytes.Equal(before, storedFile(t, second)) {
		t.Errorf("%q still leads to the first picture", second)
	}
}

// replaceSystemImages checks and stores the brand images of the form, as the identity
// form does.
func replaceSystemImages(c echo.Context, identity *model.SystemIdentity) error {
	images, errResp := readSystemImages(c)
	if errResp != nil {
		return errResp
	}
	return storeSystemImages(c, identity, images)
}

func TestNewBrandImageHasANewAddress(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range systemImageKeys {
		identity := &model.SystemIdentity{}
		checkNewAddress(t, func(fill color.Color) string {
			c, rec := imageUpload(t, key, fill)
			if err := replaceSystemImages(c, identity); err != nil {
				t.Fatalf("%s: %v: %s", key, err, rec.Body)
			}
			return *systemImageURL(identity, key)
		})
	}
}

func TestNewAvatarHasANewAddress(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active)
		VALUES (1, 'a1', 'a1@example.com', 'x', 'admin', true)`)
	t.Chdir(t.TempDir())
	checkNewAddress(t, func(fill color.Color) string {
		c, rec := imageUpload(t, "avatar", fill)
		if err := UploadAvatar(c); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		var answer struct {
			Data struct {
				AvatarURL string `json:"avatar_url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		user, err := model.GetUserByID(1)
		if err != nil {
			t.Fatal(err)
		}
		if user.AvatarURL.String != answer.Data.AvatarURL {
			t.Errorf("stored address = %q, answer = %q", user.AvatarURL.String, answer.Data.AvatarURL)
		}
		return answer.Data.AvatarURL
	})
}
