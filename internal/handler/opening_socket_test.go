package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// useOpenHub stores user 7 with an instance and runs a hub that revocations reach.
func useOpenHub(t *testing.T) *ws.Hub {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id) VALUES ('of-7');
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'of-7')`)
	hub := ws.NewHub()
	go hub.Run()
	previous := service.Realtime
	service.Realtime = hub
	t.Cleanup(func() { service.Realtime = previous })
	return hub
}

// A revocation closes the sockets that the hub holds. One that is just opening passed
// its login check and is not in the hub yet, so it must check again. The origin check
// runs between the two steps, and here it revokes the login.
func TestSocketThatOpensDuringARevocationIsClosed(t *testing.T) {
	hub := useOpenHub(t)
	previous := upgrader.CheckOrigin
	upgrader.CheckOrigin = func(*http.Request) bool {
		if err := service.DestroyAllUserSessions(7); err != nil {
			t.Error(err)
		}
		return true
	}
	t.Cleanup(func() { upgrader.CheckOrigin = previous })
	e := echo.New()
	e.GET("/ws", WebSocketHandler(hub))
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)

	conn := openSocket(t, server.URL+"/ws", newSession(t, 7))
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if !isClosedByServer(conn) {
		t.Error("the socket of the revoked login stays open")
	}
}

// The second check of a listen socket covers each way to lose the access.
func TestListenCheckSeesEachRevocation(t *testing.T) {
	for name, revoke := range map[string]string{
		"session": `DELETE FROM sessions`, "key": `DELETE FROM api_keys`,
		"session without the instance": `DELETE FROM user_instances`, "key without the instance": `DELETE FROM user_instances`,
		"session of a disabled user": `UPDATE users SET is_active = false`, "key of a disabled user": `UPDATE users SET is_active = false`,
	} {
		t.Run(name, func(t *testing.T) {
			useOpenHub(t)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if name[0] == 'k' {
				raw, _, err := model.CreateAPIKey(context.Background(), 7, "k", "")
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("X-API-Key", raw)
			} else {
				req.Header.Set("Cookie", "session="+newSession(t, 7))
			}
			c := echo.New().NewContext(req, httptest.NewRecorder())
			client := &ws.Client{UserID: 7, InstanceID: "of-7"}
			if !mayListen(c, client) {
				t.Fatal("a valid login is refused")
			}
			dbtest.MustExec(t, revoke)
			if mayListen(c, client) {
				t.Error("the revoked login may listen")
			}
		})
	}
}
