package warming

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/handler"

	"github.com/labstack/echo/v4"
)

// writeLine sends a script line of user 2 with the text to the handler.
func writeLine(t *testing.T, handle echo.HandlerFunc, sequence int, text string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"sequenceOrder":%d,"actorRole":"ACTOR_A","typingDurationSec":1,"messageContent":"%s"}`, sequence, text)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("scriptId", "id")
	c.SetParamValues("5", "800")
	c.Set("user_id", int64(2))
	c.Set("role", "user")
	if err := handle(c); err != nil && !errors.Is(err, handler.ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

// WhatsApp takes at most 65536 characters in a message. A longer line could never
// be sent and would only keep the worker of all users busy.
func TestLineLongerThanAMessageIsRefused(t *testing.T) {
	seedInvalidInput(t)
	dbtest.MustExec(t, `INSERT INTO warming_script_lines (id, script_id, sequence_order, actor_role, message_content) VALUES (800, 5, 1, 'ACTOR_A', 'old')`)
	tooLong := strings.Repeat("ş", 65537)

	for name, handle := range map[string]echo.HandlerFunc{"create": CreateWarmingScriptLine, "update": UpdateWarmingScriptLine} {
		if rec := writeLine(t, handle, 2, tooLong); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "65536") {
			t.Errorf("%s: answer = %d %s, want 400 with the limit", name, rec.Code, rec.Body)
		}
	}
	var stored string
	if err := database.AppDB.QueryRow(`SELECT string_agg(message_content, '|') FROM warming_script_lines`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "old" {
		t.Errorf("%d bytes are stored after the refusals, want the old line", len(stored))
	}
	if rec := writeLine(t, CreateWarmingScriptLine, 2, tooLong[len("ş"):]); rec.Code != http.StatusOK {
		t.Errorf("the longest text: answer = %d %s", rec.Code, rec.Body)
	}

	// The generation copies the text of a template into a script.
	body := `{"category":"c","name":"new","structure":[{"actorRole":"ACTOR_A","messageType":"ANSWER","messageOptions":["ok","` + tooLong + `"]}]}`
	requireInvalid(t, invalidCase{CreateWarmingTemplate, "", body, false, 400, "line 1: a message option"})
	requireInvalid(t, invalidCase{UpdateWarmingTemplate, "900", body, false, 400, "line 1: a message option"})
}
