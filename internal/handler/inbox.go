package handler

import (
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"
	"log"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

// newListenClient creates a hub client that carries the identity of the caller
// and receives the events of one instance.
func newListenClient(c echo.Context, hub *ws.Hub, conn *websocket.Conn, instanceID string) *ws.Client {
	userID, _ := c.Get("user_id").(int64)
	role, _ := c.Get("role").(string)
	client := ws.NewClient(hub, conn, int(userID), role == "admin")
	client.InstanceID = instanceID
	client.SessionID, _ = c.Get("session_id").(string)
	if key, ok := c.Get("api_key").(*model.APIKey); ok {
		client.APIKeyID = key.ID
	}
	return client
}

// GET /listen/:instanceId - WebSocket endpoint to listen for incoming messages
func ListenMessages(hub *ws.Hub) echo.HandlerFunc {
	return func(c echo.Context) error {
		instanceID := c.Param("instanceId")

		// Validate instanceID
		if instanceID == "" {
			return ErrorResponse(c, 400, "instanceId is required", "VALIDATION_ERROR", "")
		}

		// Validate session exists and is connected
		session, err := service.GetSession(instanceID)
		if err != nil {
			return ErrorResponse(c, 404, "Session not found", "SESSION_NOT_FOUND", "Please login first")
		}

		if !session.IsConnected {
			return ErrorResponse(c, 400, "Session is not connected", "NOT_CONNECTED", "Please check /status endpoint")
		}

		if !session.Client.IsConnected() {
			return ErrorResponse(c, 400, "WhatsApp connection lost", "CONNECTION_LOST", "Please reconnect")
		}

		if session.Client.Store.ID == nil {
			return ErrorResponse(c, 400, "Not logged in", "NOT_LOGGED_IN", "Please scan QR code first")
		}

		conn, err := upgradeSocket(c)
		if err != nil {
			return err
		}

		client := newListenClient(c, hub, conn, instanceID)
		serveSocket(hub, client, func() bool { return mayListen(c, client) })
		log.Printf("Client connected to listen instance: %s", instanceID)
		return nil
	}
}

// mayListen checks the API key or the session of the request again, and the access to
// the instance.
func mayListen(c echo.Context, client *ws.Client) bool {
	var err error
	if key := c.Request().Header.Get("X-API-Key"); key != "" {
		_, err = model.ValidateAPIKey(c.Request().Context(), key)
	} else if cookie, cookieErr := c.Cookie("session"); cookieErr != nil {
		err = cookieErr
	} else {
		_, err = model.GetAuthSessionByToken(cookie.Value)
	}
	if err == nil && !client.IsAdmin {
		_, err = model.CheckUserInstancePermission(int64(client.UserID), client.InstanceID)
	}
	return err == nil
}
