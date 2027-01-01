package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// mediaForm returns a complete upload form and its content type.
func mediaForm(t *testing.T) ([]byte, string) {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	err := errors.Join(
		form.WriteField("to", "+919000000000"),
		form.WriteField("groupJid", "1@g.us"),
	)
	file, fileErr := form.CreateFormFile("file", "a.pdf")
	if err := errors.Join(err, fileErr); err != nil {
		t.Fatal(err)
	}
	_, err = file.Write(bytes.Repeat([]byte("x"), 4096))
	if err := errors.Join(err, form.Close()); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), form.FormDataContentType()
}

// slowBody gives the second half of its data after a pause.
type slowBody struct {
	first, second io.Reader
	pause         time.Duration
}

func (b *slowBody) Read(p []byte) (int, error) {
	n, err := b.first.Read(p)
	if err != io.EOF {
		return n, err
	}
	time.Sleep(b.pause)
	b.pause = 0
	return b.second.Read(p)
}

// errorCodeOf returns error.code of an answer.
func errorCodeOf(t *testing.T, body io.Reader) string {
	t.Helper()
	var answer struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(body).Decode(&answer); err != nil {
		t.Fatalf("answer: %v", err)
	}
	return answer.Error.Code
}

// A large file on a slow connection arrives after the ReadTimeout of the server.
// The upload must go on to the next check, here the search for the sender.
func TestSlowUploadIsAccepted(t *testing.T) {
	dbtest.UseSchema(t)
	form, contentType := mediaForm(t)
	e := echo.New()
	e.Use(middleware.BodyLimit("100M"), middleware.Gzip()) // as in the real server
	e.POST("/send/:instanceId", SendMediaFile)
	e.POST("/send-group/:instanceId", SendGroupMedia)
	e.POST("/number/:phoneNumber", SendMediaFileByNumber)
	e.POST("/number-group/:phoneNumber", SendGroupMediaByNumber)
	server := httptest.NewUnstartedServer(e)
	server.Config.ReadTimeout, server.Config.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	for path, want := range map[string]string{
		"/send/unknown":              "SESSION_NOT_FOUND",
		"/send-group/unknown":        "SESSION_NOT_FOUND",
		"/number/919000000001":       "NO_ACTIVE_INSTANCE",
		"/number-group/919000000001": "NO_ACTIVE_INSTANCE",
	} {
		t.Run(path, func(t *testing.T) {
			half := len(form) / 2
			body := &slowBody{bytes.NewReader(form[:half]), bytes.NewReader(form[half:]), 700 * time.Millisecond}
			resp, err := http.Post(server.URL+path, contentType, body)
			if err != nil {
				t.Fatalf("the client got no answer: %v", err)
			}
			code := errorCodeOf(t, resp.Body)
			if err := resp.Body.Close(); err != nil {
				t.Errorf("close the answer: %v", err)
			}
			if code != want {
				t.Errorf("code = %s, want %s", code, want)
			}
		})
	}
}

// failingBody ends the data with an error.
type failingBody struct {
	io.Reader
	err error
}

func (b failingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		err = b.err
	}
	return n, err
}

// The client sent every field, so an answer that names a missing field sends its
// developer to the wrong place.
func TestBrokenUploadNamesItsReason(t *testing.T) {
	form, contentType := mediaForm(t)
	for name, tc := range map[string]struct {
		body   io.Reader
		status int
		code   string
	}{
		"connection ended": {bytes.NewReader(form[:len(form)/2]), 400, "UPLOAD_INCOMPLETE"},
		"time ran out":     {failingBody{bytes.NewReader(form[:len(form)/2]), os.ErrDeadlineExceeded}, 400, "UPLOAD_TIMEOUT"},
		"over the limit":   {failingBody{bytes.NewReader(form[:len(form)/2]), echo.ErrStatusRequestEntityTooLarge}, 413, "FILE_TOO_LARGE"},
		"field is missing": {strings.NewReader("--x--\r\n"), 400, "VALIDATION_ERROR"},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", tc.body)
			req.Header.Set(echo.HeaderContentType, contentType)
			if name == "field is missing" {
				req.Header.Set(echo.HeaderContentType, "multipart/form-data; boundary=x")
			}
			rec := httptest.NewRecorder()
			if err := SendMediaFile(echo.New().NewContext(req, rec)); !errors.Is(err, ErrResponseWritten) {
				t.Fatalf("error = %v, want a refusal", err)
			}
			if code := errorCodeOf(t, rec.Body); rec.Code != tc.status || code != tc.code {
				t.Errorf("answer = %d %s, want %d %s", rec.Code, code, tc.status, tc.code)
			}
		})
	}
}
