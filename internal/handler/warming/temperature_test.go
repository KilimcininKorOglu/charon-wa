package warming

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/config"
	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// createdTemperature creates an AI room and returns the temperature of the answer.
func createdTemperature(t *testing.T, number, field string) any {
	t.Helper()
	body := `{"name":"r","senderInstanceId":"on","scriptId":5,"roomType":"HUMAN_VS_BOT","whitelistedNumber":"` + number + `","aiEnabled":true` + field + `}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if err := CreateWarmingRoom(c); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	var answer struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	return answer.Data["aiTemperature"]
}

func useDefaultTemperature(t *testing.T, value float64) {
	t.Helper()
	previous := config.AIDefaultTemperature
	config.AIDefaultTemperature = value
	t.Cleanup(func() { config.AIDefaultTemperature = previous })
}

// 0 is a value of the range 0 to 2. Only a missing temperature means the default.
func TestTemperatureZeroIsKept(t *testing.T) {
	seedInvalidInput(t)
	useDefaultTemperature(t, 0.9)
	if got := createdTemperature(t, "+919000000011", `,"aiTemperature":0`); got != 0.0 {
		t.Errorf("temperature 0: answer = %v, want 0", got)
	}
	if got := createdTemperature(t, "+919000000012", ""); got != 0.9 {
		t.Errorf("no temperature: answer = %v, want the default 0.9", got)
	}
}

// Older versions stored 0 for a missing temperature and then used the default. Those
// rooms must keep their behavior after the update, and a later 0 must stay.
func TestOldRoomsKeepTheirTemperature(t *testing.T) {
	seedInvalidInput(t)
	useDefaultTemperature(t, 0.9)
	stored := func() (value float64) {
		t.Helper()
		if err := database.AppDB.QueryRow(`SELECT ai_temperature FROM warming_rooms WHERE id = $1`, storedRoom).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}

	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_temperature = 0; DELETE FROM system_settings WHERE key = 'ai_temperature_zero_v1'`)
	helper.InitCustomSchema()
	if got := stored(); got != 0.9 {
		t.Errorf("after the update: temperature = %v, want the default 0.9", got)
	}

	dbtest.MustExec(t, `UPDATE warming_rooms SET ai_temperature = 0`)
	helper.InitCustomSchema()
	if got := stored(); got != 0 {
		t.Errorf("after the next start: temperature = %v, want the chosen 0", got)
	}
}
