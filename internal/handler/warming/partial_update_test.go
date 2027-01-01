package warming

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"charon/config"
	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

// seedLiveRoom stores an auto-reply room of user 2 whose every setting differs from
// the default.
func seedLiveRoom(t *testing.T) {
	t.Helper()
	seedInvalidInput(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET interval_min_seconds = 7, interval_max_seconds = 9, send_real_message = true,
		reply_delay_min = 3, reply_delay_max = 4, ai_enabled = true, ai_provider = 'gemini', ai_model = 'm', ai_system_prompt = 'Sell shoes',
		ai_temperature = 0.2, ai_max_tokens = 99, fallback_to_script = false`)
}

// storedRoomFields returns the columns of the room without its time of change.
func storedRoomFields(t *testing.T) map[string]any {
	t.Helper()
	var raw []byte
	if err := database.AppDB.QueryRow(`SELECT to_jsonb(r) - 'updated_at' FROM warming_rooms r WHERE id = $1`, storedRoom).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// updateRoom sends the body as user 2 and returns the status of the answer.
func updateRoom(t *testing.T, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(storedRoom)
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if err := UpdateWarmingRoom(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

// A client that changes one setting of a live room must not turn off its sending or
// delete its AI instructions. A value that the client sends is stored, also an empty
// one.
func TestRoomUpdateKeepsTheOmittedFields(t *testing.T) {
	for body, changed := range map[string]map[string]any{
		`{}`:                                    {},
		`{"name":"new","aiEnabled":null}`:       {"name": "new"},
		`{"whitelistedNumber":"+919000000001"}`: {"whitelisted_number": "919000000001"},
		`{"sendRealMessage":false,"aiEnabled":false}`: {"send_real_message": false, "ai_enabled": false},
		`{"aiSystemPrompt":"","aiTemperature":0}`:     {"ai_system_prompt": "", "ai_temperature": 0.0},
		`{"replyDelayMax":8,"fallbackToScript":true}`: {"reply_delay_max": 8.0, "fallback_to_script": true},
	} {
		t.Run(body, func(t *testing.T) {
			seedLiveRoom(t)
			want := storedRoomFields(t)
			maps.Copy(want, changed)
			if status := updateRoom(t, body); status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
			if got := storedRoomFields(t); !reflect.DeepEqual(got, want) {
				t.Errorf("stored room = %v, want %v", got, want)
			}
		})
	}
}

// The digits of a stored number have no +. The parser reads such digits as a national
// number first, so an update that omits the number must not read them again.
func TestRoomUpdateDoesNotReadTheStoredNumberAgain(t *testing.T) {
	previous := config.PhoneRegion()
	t.Cleanup(func() { config.SetPhoneRegion(previous) })
	config.SetPhoneRegion("US")
	seedLiveRoom(t)
	dbtest.MustExec(t, `UPDATE warming_rooms SET whitelisted_number = '6502530000'`)
	if status := updateRoom(t, `{"name":"new"}`); status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if number := storedRoomFields(t)["whitelisted_number"]; number != "6502530000" {
		t.Errorf("stored number = %v, want the same as before", number)
	}
}
