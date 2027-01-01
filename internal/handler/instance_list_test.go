package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// When the access list of a user cannot be read, the instance list must fail.
// An empty list with 200 tells the user that they have no instances. The
// response must not show the database error.
func TestInstanceListFailsWhenTheAccessListCannotBeRead(t *testing.T) {
	dbtest.InterruptReads(t, "user_instances")

	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/instances?all=true", nil), rec)
	c.Set("user_claims", &service.Claims{UserID: 7, Role: "user"})

	if err := GetAllInstances(c); !errors.Is(err, ErrResponseWritten) {
		t.Fatalf("handler returned %v, want ErrResponseWritten", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), dbtest.ErrInterrupted.Error()) {
		t.Errorf("response shows the database error: %s", rec.Body)
	}
}
