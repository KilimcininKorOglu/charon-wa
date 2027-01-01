package handler

import (
	"context"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

// revokeFixture is a running hub with open sockets, by name.
type revokeFixture struct {
	hub     *ws.Hub
	sockets map[string]*websocket.Conn
	phone   string // session token of user 7 on a second device
	apiKey  int
}

// openSocket dials the server as the owner of a session or of an API key.
func openSocket(t *testing.T, url, session string) *websocket.Conn {
	t.Helper()
	header := http.Header{}
	if session != "" {
		header.Set("Cookie", "session="+session)
	}
	conn, response, err := websocket.DefaultDialer.Dial(strings.Replace(url, "http", "ws", 1), header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatalf("close handshake body: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("close socket: %v", err)
		}
	})
	return conn
}

// listenAs opens a listen socket of user 7 the way ListenMessages does after
// its WhatsApp checks.
func listenAs(hub *ws.Hub, identity map[string]any) echo.HandlerFunc {
	return func(c echo.Context) error {
		for key, value := range identity {
			c.Set(key, value)
		}
		conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
		if err != nil {
			return err
		}
		client := newListenClient(c, hub, conn, "of-7")
		hub.Register(client)
		go client.WritePump()
		go client.ReadPump()
		return nil
	}
}

func newSession(t *testing.T, userID int64) string {
	t.Helper()
	user, err := model.GetUserByID(userID)
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateUserSession(user, "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return token
}

// openSockets stores admin 1 and users 7 and 8, and opens their sockets.
func openSockets(t *testing.T) revokeFixture {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES
		(1, 'u1', 'u1@example.com', 'x', 'admin'), (7, 'u7', 'u7@example.com', 'x', 'user'), (8, 'u8', 'u8@example.com', 'x', 'user')`)
	dbtest.MustExec(t, `INSERT INTO instances (instance_id) VALUES ('of-7')`)
	dbtest.MustExec(t, `INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'of-7')`)
	_, key, err := model.CreateAPIKey(context.Background(), 7, "k", "")
	if err != nil {
		t.Fatalf("create API key: %v", err)
	}

	hub := ws.NewHub()
	go hub.Run()
	previous := service.Realtime
	service.Realtime = hub
	t.Cleanup(func() { service.Realtime = previous })

	laptop, phone := newSession(t, 7), newSession(t, 7)
	session, err := model.GetAuthSessionByToken(laptop)
	if err != nil {
		t.Fatal(err)
	}
	identity := map[string]any{"user_id": int64(7), "role": "user"}
	e := echo.New()
	e.GET("/ws", WebSocketHandler(hub))
	e.GET("/listen", listenAs(hub, mergeIdentity(identity, "session_id", session.SessionID)))
	e.GET("/listen-key", listenAs(hub, mergeIdentity(identity, "api_key", key)))
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)

	fixture := revokeFixture{hub: hub, phone: phone, apiKey: key.ID, sockets: map[string]*websocket.Conn{
		"laptop":        openSocket(t, server.URL+"/ws", laptop),
		"laptop listen": openSocket(t, server.URL+"/listen", ""),
		"phone":         openSocket(t, server.URL+"/ws", phone),
		"key listen":    openSocket(t, server.URL+"/listen-key", ""),
		"other user":    openSocket(t, server.URL+"/ws", newSession(t, 8)),
	}}
	fixture.waitUntilRegistered(t)
	return fixture
}

func mergeIdentity(base map[string]any, key string, value any) map[string]any {
	merged := maps.Clone(base)
	merged[key] = value
	return merged
}

// waitUntilRegistered returns after every socket received an event. The dial
// returns before the server registers the client.
func (f revokeFixture) waitUntilRegistered(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				f.hub.Publish(ws.WsEvent{Event: "ready"})
				f.hub.BroadcastToInstance("of-7", map[string]any{})
			}
		}
	}()
	for name, conn := range f.sockets {
		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatalf("socket %q is not ready: %v", name, err)
		}
	}
	close(stop)
	<-done
}

// closedSockets returns the names of the sockets that the server closed.
func (f revokeFixture) closedSockets(t *testing.T) []string {
	t.Helper()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var closed []string
	for name, conn := range f.sockets {
		if err := conn.SetReadDeadline(time.Now().Add(700 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			if isClosedByServer(conn) {
				mu.Lock()
				defer mu.Unlock()
				closed = append(closed, name)
			}
		})
	}
	wg.Wait()
	slices.Sort(closed)
	return closed
}

// isClosedByServer reads until the connection ends or its deadline passes.
func isClosedByServer(conn *websocket.Conn) bool {
	var err error
	for err == nil {
		_, _, err = conn.ReadMessage()
	}
	timeout, ok := errors.AsType[net.Error](err)
	return !ok || !timeout.Timeout()
}

// callAs runs a handler as a user with the given route parameters.
func callAs(t *testing.T, handler echo.HandlerFunc, userID int64, role, cookie string, params map[string]string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if cookie != "" {
		req.Header.Set("Cookie", "session="+cookie)
	}
	c := echo.New().NewContext(req, httptest.NewRecorder())
	var names, values []string
	for name, value := range params {
		names, values = append(names, name), append(values, value)
	}
	c.SetParamNames(names...)
	c.SetParamValues(values...)
	c.Set("user_claims", &service.Claims{UserID: userID, Role: role})
	if err := handler(c); err != nil {
		t.Fatal(err)
	}
}

// The server checks an identity only when a socket opens. A revoked login or
// access right must therefore close its sockets, and no other ones.
func TestRevokedLoginClosesItsSockets(t *testing.T) {
	all := []string{"key listen", "laptop", "laptop listen", "phone"}
	update := func(body string) func(*testing.T, revokeFixture) {
		return func(t *testing.T, _ revokeFixture) {
			if status := adminCall(UpdateUser, 1, 7, body); status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
		}
	}
	cases := map[string]struct {
		revoke func(*testing.T, revokeFixture)
		want   []string
	}{
		"nothing":     {func(*testing.T, revokeFixture) {}, nil},
		"rename":      {update(`{"full_name":"New"}`), nil},
		"deactivate":  {update(`{"is_active":false}`), all},
		"role change": {update(`{"role":"viewer"}`), all},
		"delete the user": {func(t *testing.T, _ revokeFixture) {
			if status := adminCall(DeleteUser, 1, 7, ""); status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
		}, all},
		"sign out on the phone": {func(t *testing.T, f revokeFixture) {
			callAs(t, LogoutUser, 7, "user", f.phone, nil)
		}, []string{"phone"}},
		"remove the instance": {func(t *testing.T, _ revokeFixture) {
			callAs(t, RevokeInstance, 1, "admin", "", map[string]string{"id": "7", "instanceId": "of-7"})
		}, []string{"key listen", "laptop listen"}},
		"delete the API key": {func(t *testing.T, f revokeFixture) {
			callAs(t, DeleteAPIKey, 7, "user", "", map[string]string{"id": strconv.Itoa(f.apiKey)})
		}, []string{"key listen"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fixture := openSockets(t)
			tc.revoke(t, fixture)
			if got := fixture.closedSockets(t); !slices.Equal(got, tc.want) {
				t.Errorf("closed %q, want %q", got, tc.want)
			}
		})
	}
}
