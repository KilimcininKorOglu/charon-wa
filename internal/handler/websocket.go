package handler

import (
	"errors"
	"log"
	"net/http"
	"slices"

	"charon/config"
	"charon/internal/model"
	"charon/internal/ws"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

// Gorilla WebSocket upgrader with origin validation — reuses the origin list
// parsed at startup so a restart is required to rotate allowed origins
// (matches the CORS middleware behaviour).
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true // Non-browser clients (curl, Postman)
		}
		return slices.Contains(config.CorsAllowOrigins, origin)
	},
}

// upgradeSocket opens the WebSocket of the request. The upgrader answers a refused
// request itself, so the caller must not write a second answer.
func upgradeSocket(c echo.Context) (*websocket.Conn, error) {
	// The CheckOrigin of the upgrader refuses a foreign browser origin.
	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil) // nosemgrep: go.gorilla.security.audit.websocket-missing-origin-check.websocket-missing-origin-check
	if err != nil {
		log.Printf("ws upgrade error: %v", err)
		return nil, ErrResponseWritten
	}
	return conn, nil
}

// serveSocket registers the client and starts it. A logout or a revoked access closes
// only the sockets that the hub holds, so it misses one that is still opening. Hence
// allowed checks the login of the client again after the registration.
func serveSocket(hub *ws.Hub, client *ws.Client, allowed func() bool) {
	hub.Register(client)
	if !allowed() {
		hub.Disconnect(func(other *ws.Client) bool { return other == client })
	}
	go client.WritePump()
	go client.ReadPump()
}

// WebSocketHandler handles WS connections on the /ws route with cookie-based session auth
func WebSocketHandler(hub *ws.Hub) echo.HandlerFunc {
	return func(c echo.Context) error {
		// Read session cookie from the HTTP upgrade request
		cookie, err := c.Request().Cookie("session")
		if err != nil || cookie.Value == "" {
			return ErrorResponse(c, http.StatusUnauthorized, "Authentication required. Session cookie missing.", "UNAUTHORIZED", "")
		}

		// Validate session
		session, err := model.GetAuthSessionByToken(cookie.Value)
		if errors.Is(err, model.ErrSessionNotFound) || errors.Is(err, model.ErrSessionExpired) || errors.Is(err, model.ErrUserInactive) {
			return ErrorResponse(c, http.StatusUnauthorized, "Invalid or expired session", "SESSION_EXPIRED", err.Error())
		}
		if err != nil {
			return ErrorResponse(c, http.StatusInternalServerError, "Failed to check the session", "DB_ERROR", err.Error())
		}

		conn, err := upgradeSocket(c)
		if err != nil {
			return err
		}

		client := ws.NewClient(hub, conn, int(session.UserID), session.Role == "admin")
		client.IsViewer = session.Role == "viewer"
		client.SessionID = session.SessionID
		serveSocket(hub, client, func() bool {
			_, err := model.GetAuthSessionByToken(cookie.Value)
			return err == nil
		})
		return nil
	}
}
