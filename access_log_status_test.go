package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// An operator searches the access log for failed requests. The entry must have the
// status that the client got, and the log must name the reason of a server error.
func TestAccessLogHasTheStatusOfTheAnswer(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	e.GET("/broken", func(echo.Context) error { return errors.New("the reason") })
	e.GET("/refused", func(echo.Context) error { return echo.NewHTTPError(http.StatusTeapot) })
	e.GET("/fine", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })

	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	defer log.SetOutput(output)
	for path, want := range map[string]int{"/broken": 500, "/refused": http.StatusTeapot, "/fine": 204} {
		logged.Reset()
		if status := serveGet(e, path, nil).Code; status != want {
			t.Errorf("%s: answer = %d, want %d", path, status, want)
		}
		_, line, found := strings.Cut(logged.String(), "{")
		if !found {
			t.Fatalf("%s: no entry in %q", path, logged)
		}
		var entry struct {
			Status int `json:"status"`
		}
		if err := json.NewDecoder(strings.NewReader("{" + line)).Decode(&entry); err != nil {
			t.Fatalf("%s: %v: %q", path, err, logged)
		}
		if entry.Status != want {
			t.Errorf("%s: logged status = %d, want %d", path, entry.Status, want)
		}
		if named := strings.Contains(logged.String(), "the reason"); named != (want == 500) {
			t.Errorf("%s: the log names the reason = %v: %q", path, named, logged)
		}
	}
}
