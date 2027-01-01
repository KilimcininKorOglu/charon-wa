package handler

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
	"go.mau.fi/whatsmeow"
)

// Store cancel functions for each instance
var qrCancelFuncs = make(map[string]context.CancelFunc)
var qrCancelMutex sync.RWMutex

//**********************************
//
// WHATSAPP INSTANCE AUTHENTICATION
//
//**********************************
//SECTION LOGIN WHATSAPP
//
//**********************************

// Generate random instance ID
func generateInstanceID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// POST /login
func Login(c echo.Context) error {
	instanceID := generateInstanceID()

	// payload input
	var req struct {
		Circle string `json:"circle"`
	}
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, 400, "Invalid request body", "BAD_REQUEST", err.Error())
	}
	if strings.TrimSpace(req.Circle) == "" {
		return ErrorResponse(c, 400, "Field 'circle' is required", "CIRCLE_REQUIRED", "")
	}

	if problem := tooLong(textField{"circle", req.Circle, maxCircle}); problem != "" {
		return ErrorResponse(c, 400, problem, "VALIDATION_ERROR", "")
	}

	// Get current user from context (set by session middleware)
	userClaims, _ := c.Get("user_claims").(*service.Claims)

	// Only admin and user roles may create instances
	if userClaims != nil && userClaims.Role == "viewer" {
		return ErrorResponse(c, 403, "Viewers cannot create instances", "FORBIDDEN", "")
	}

	if _, err := service.CreateSession(instanceID); err != nil {
		return ErrorResponse(c, 400, "Failed to create session", "CREATE_SESSION_FAILED", err.Error())
	}

	var createdBy sql.NullInt64
	if userClaims != nil {
		createdBy = sql.NullInt64{Int64: userClaims.UserID, Valid: true}
	}

	instance := &model.Instance{
		InstanceID:  instanceID,
		Status:      "qr_required",
		IsConnected: false,
		CreatedAt:   time.Now().UTC(), // the column has no time zone
		Circle:      req.Circle,
		CreatedBy:   createdBy,
	}

	if errResp := persistNewInstance(c, instance, userClaims); errResp != nil {
		// Without a stored instance nobody could remove the session again.
		service.DeleteSessionFromMemory(instanceID)
		return errResp
	}

	return SuccessResponse(c, 200, "Instance created, QR code required", map[string]any{
		"instanceId": instanceID,
		"status":     "qr_required",
		"nextStep":   "Call GET /qr/:instanceId to get QR code",
	})
}

// persistNewInstance stores a freshly created instance and grants its creator
// access. A non-admin goes through the atomic path, which checks the per-user
// cap in the same transaction so concurrent requests cannot bypass it.
func persistNewInstance(c echo.Context, instance *model.Instance, userClaims *service.Claims) error {
	if userClaims != nil && userClaims.Role != "admin" {
		maxInstances := instanceLimit()
		err := model.CreateInstanceAtomic(instance, userClaims.UserID, maxInstances)
		if errors.Is(err, model.ErrInstanceLimitReached) {
			return ErrorResponse(c, 429, "Instance creation limit reached", "INSTANCE_LIMIT",
				fmt.Sprintf("Maximum %d instances per user", maxInstances))
		}
		if err != nil {
			return ErrorResponse(c, 500, "Failed to insert instance", "DB_INSERT_FAILED", err.Error())
		}
		return nil
	}

	// Admin has no instance cap — use the plain insert path.
	if err := model.InsertInstance(instance); err != nil {
		return ErrorResponse(c, 500, "Failed to insert instance", "DB_INSERT_FAILED", err.Error())
	}
	if instance.CreatedBy.Valid {
		if err := model.AssignInstanceToUser(instance.CreatedBy.Int64, instance.InstanceID, "access"); err != nil {
			log.Printf("⚠️ Warning: Failed to assign access for instance %s to user %d: %v",
				instance.InstanceID, instance.CreatedBy.Int64, err)
		}
	}
	return nil
}

// requireStoredInstance answers 404 for an instance that does not exist or was deleted.
func requireStoredInstance(c echo.Context, instanceID string) error {
	_, err := model.GetInstanceByInstanceID(instanceID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrorResponse(c, http.StatusNotFound, "Instance not found", "INSTANCE_NOT_FOUND", "")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to get instance", "DB_QUERY_FAILED", err.Error())
	}
	return nil
}

// reservePairing starts the 3 minutes of a pairing, unless one runs for the instance. The
// check and the reservation are one step, so of two requests at once only one gets it.
// The caller must call release when the pairing ends.
func reservePairing(instanceID string) (ctx context.Context, release func(), free bool) {
	qrCancelMutex.Lock()
	defer qrCancelMutex.Unlock()
	if _, running := qrCancelFuncs[instanceID]; running {
		return nil, nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	qrCancelFuncs[instanceID] = cancel
	return ctx, func() {
		qrCancelMutex.Lock()
		delete(qrCancelFuncs, instanceID)
		qrCancelMutex.Unlock()
		cancel()
	}, true
}

// pairingSession returns the session of the instance. After a logout there is none, so
// it creates a new one.
func pairingSession(instanceID string) (*model.Session, error) {
	if session, err := service.GetSession(instanceID); err == nil && session != nil {
		return session, nil
	}
	fmt.Println("⚠ Session not found in memory, creating new session for instance:", instanceID)
	session, err := service.CreateSession(instanceID)
	if err != nil {
		return nil, err
	}
	fmt.Println("✓ New session created for existing instance:", instanceID)
	return session, nil
}

// GET /qr/:instanceId
func GetQR(c echo.Context) error {

	instanceID := c.Param("instanceId")

	// Without its row the linked account would be in no list, and nobody could end it.
	if errResp := requireStoredInstance(c, instanceID); errResp != nil {
		return errResp
	}

	ctx, release, free := reservePairing(instanceID)
	if !free {
		return ErrorResponse(c, 409, "QR generation already in progress, please wait", "QR_IN_PROGRESS", "Please wait or cancel the current QR generation first.")
	}

	session, err := pairingSession(instanceID)
	if err != nil {
		release()
		return ErrorResponse(c, 500, "Failed to create session", "CREATE_SESSION_FAILED", err.Error())
	}

	if session.IsConnected {
		release()
		return SuccessResponse(c, 200, "Already connected", map[string]any{
			"status": "already_connected",
			"jid":    session.Client.Store.ID.String(),
		})
	}

	go runQRGeneration(ctx, release, session, instanceID)

	// Return response immediately without waiting for QR generation to complete
	return SuccessResponse(c, 200, "QR generation started", map[string]any{
		"status":      "generating",
		"message":     "QR codes will be sent via WebSocket. Listen to QR_GENERATED event.",
		"instance_id": instanceID,
		"timeout":     "3 minutes",
	})
}

// publishWSEvent broadcasts one event when a realtime publisher is configured.
func publishWSEvent(event string, data any) {
	if service.Realtime == nil {
		return
	}
	service.Realtime.Publish(ws.WsEvent{
		Event:     event,
		Timestamp: time.Now().UTC(),
		Data:      data,
	})
}

// runQRGeneration drives one QR pairing attempt to completion and reports every
// step over the WebSocket. It always releases the reservation of the instance.
func runQRGeneration(ctx context.Context, release func(), session *model.Session, instanceID string) {
	defer release()

	qrChan, err := session.Client.GetQRChannel(ctx)
	if err != nil {
		log.Printf("Failed to get QR channel for instance %s: %v", instanceID, err)
		// Broadcast sanitized error — raw whatsmeow detail stays in the server log.
		publishWSEvent(ws.EventInstanceError, map[string]any{
			"instance_id": instanceID,
			"code":        "qr_channel_failed",
			"error":       "Could not start QR session. Please try again.",
		})
		return
	}

	if err := session.Client.Connect(); err != nil {
		log.Printf("Failed to connect client for instance %s: %v", instanceID, err)
		publishWSEvent(ws.EventInstanceError, map[string]any{
			"instance_id": instanceID,
			"code":        "connect_failed",
			"error":       "Could not connect the instance. Please try again.",
		})
		return
	}

	followPairing(ctx, instanceID, qrChan)
}

// followPairing handles the events of the pairing until it ends. It also waits for
// the context, because a logout stops the library without an event and leaves the
// channel open.
func followPairing(ctx context.Context, instanceID string, qrChan <-chan whatsmeow.QRChannelItem) {
	for {
		var evt whatsmeow.QRChannelItem
		open := true
		select {
		case <-ctx.Done():
		case evt, open = <-qrChan:
		}

		if ctx.Err() != nil {
			publishPairingStop(instanceID, ctx.Err())
			return
		}
		if !open {
			println("\n✗ QR channel closed for instance:", instanceID)
			publishWSEvent(ws.EventInstanceError, map[string]any{
				"instance_id": instanceID,
				"error":       "The pairing ended unexpectedly. Please try again.",
			})
			return
		}
		if done := handleQREvent(instanceID, evt); done {
			return
		}
	}
}

// publishPairingStop tells the clients that the time limit or a cancellation ended the
// pairing. A logout and a deletion of the instance also cancel it.
func publishPairingStop(instanceID string, reason error) {
	println("\n✗ QR generation ended for instance:", instanceID, "->", reason.Error())
	event, status := ws.EventQRCancelled, "cancelled"
	if errors.Is(reason, context.DeadlineExceeded) {
		event, status = ws.EventQRTimeout, "timeout"
	}
	publishWSEvent(event, map[string]any{"instance_id": instanceID, "status": status})
}

// endPairing ends a running pairing and reports whether there was one.
func endPairing(instanceID string) bool {
	qrCancelMutex.RLock()
	cancel, exists := qrCancelFuncs[instanceID]
	qrCancelMutex.RUnlock()
	if exists {
		cancel()
	}
	return exists
}

const unsupportedPairing = "WhatsApp asks for a passkey to link this account, which Charon does not support."

// pairingErrors maps the events that end a pairing without a link to the text for the
// user.
var pairingErrors = map[string]string{
	whatsmeow.QRChannelEventError:                      "WhatsApp did not accept the pairing. Please try again.",
	whatsmeow.QRChannelEventPasskeyRequest:             unsupportedPairing,
	whatsmeow.QRChannelEventPasskeyResponse:            unsupportedPairing,
	whatsmeow.QRChannelErrUnexpectedEvent.Event:        "WhatsApp refused the connection. Please try again in a few minutes.",
	whatsmeow.QRChannelClientOutdated.Event:            "WhatsApp no longer accepts this version of Charon. Please update Charon.",
	whatsmeow.QRChannelScannedWithoutMultidevice.Event: "WhatsApp on the phone does not support linked devices. Please update it and scan the code again.",
}

// handleQREvent processes one QR channel event and reports whether the pairing
// attempt is finished.
func handleQREvent(instanceID string, evt whatsmeow.QRChannelItem) bool {
	switch evt.Event {
	case whatsmeow.QRChannelEventCode:
		publishQRCode(instanceID, evt.Code)
		return false

	case whatsmeow.QRChannelSuccess.Event:
		println("\n✓ QR Scanned! Pairing successful for instance:", instanceID)
		publishWSEvent(ws.EventQRSuccess, map[string]any{
			"instance_id": instanceID,
			"status":      "connected",
		})
		return true

	case whatsmeow.QRChannelTimeout.Event:
		println("\n✗ QR Timeout for instance:", instanceID)
		publishWSEvent(ws.EventQRTimeout, map[string]any{
			"instance_id": instanceID,
			"status":      "timeout",
		})
		return true

	default:
		log.Printf("Pairing event of instance %s: %s (%v)", instanceID, evt.Event, evt.Error)
		message, failed := pairingErrors[evt.Event]
		if failed {
			publishWSEvent(ws.EventInstanceError, map[string]any{
				"instance_id": instanceID,
				"code":        evt.Event,
				"error":       message,
			})
		}
		return failed
	}
}

// publishQRCode stores a freshly issued QR code and broadcasts it. The code is
// valid for 60 seconds, after which whatsmeow issues a replacement. It is a
// pairing secret, so it must not reach the log.
func publishQRCode(instanceID, code string) {
	println("\n=== QR code issued for instance:", instanceID)

	expiresAt := time.Now().UTC().Add(60 * time.Second) // the column has no time zone
	if err := model.UpdateInstanceQR(instanceID, code, expiresAt); err != nil {
		log.Printf("Failed to update QR info in database for instance %s: %v", instanceID, err)
	}

	publishWSEvent(ws.EventQRGenerated, ws.QRGeneratedData{
		InstanceID:  instanceID,
		PhoneNumber: "",
		QRData:      code,
		ExpiresAt:   expiresAt,
	})

	println("QR sent via WebSocket. Waiting for scan or next QR refresh...")
}

// DELETE /qr/:instanceId - Cancel QR generation
func CancelQR(c echo.Context) error {
	instanceID := c.Param("instanceId")

	if !endPairing(instanceID) {
		return ErrorResponse(c, 404, "No active QR generation", "NO_QR_SESSION", "No QR generation in progress for this instance.")
	}
	return SuccessResponse(c, 200, "QR generation cancelled successfully", map[string]any{
		"instance_id": instanceID,
		"status":      "cancelled",
	})
}

// GET /status/:instanceId
func GetStatus(c echo.Context) error {
	instanceID := c.Param("instanceId")

	session, err := service.GetSession(instanceID)
	if err != nil {
		return ErrorResponse(c, 404, "Session not found", "SESSION_NOT_FOUND", "")
	}

	return SuccessResponse(c, 200, "Status retrieved", map[string]any{
		"instanceId":  instanceID,
		"isConnected": session.IsConnected,
		"jid":         session.JID,
	})
}

// GET /instances?all=true&page=1&limit=100
func GetAllInstances(c echo.Context) error {

	userClaims := getClaims(c)
	if userClaims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	sessions := service.GetAllSessions()
	var filter model.InstanceFilter
	filter.Limit, filter.Offset = instanceListPaging(c)
	if userClaims.Role != "admin" {
		filter.UserID = &userClaims.UserID
	}
	if c.QueryParam("all") != "true" {
		filter.Only = connectedInstanceIDs(sessions)
	}

	dbInstances, total, err := model.ListInstances(filter)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to get instances", "DB_QUERY_FAILED", err.Error())
	}

	instances := make([]model.InstanceResp, 0, len(dbInstances))
	for _, inst := range dbInstances {
		resp := instanceRespWithSession(inst, sessions)
		if userClaims.Role == "viewer" {
			resp.WebhookURL = "" // it can hold a token, and a viewer may not set it
			resp.QRCode = ""     // who scans it connects the own WhatsApp account
		}
		instances = append(instances, resp)
	}

	return SuccessResponse(c, http.StatusOK, "Instances retrieved", map[string]any{
		"total":     total,
		"instances": instances,
	})
}

// connectedInstanceIDs returns the instances with a live WhatsApp session. The
// result is never nil, because a nil filter selects every instance.
func connectedInstanceIDs(sessions map[string]*model.Session) []string {
	connected := []string{}
	for id, session := range sessions {
		if session.IsConnected {
			connected = append(connected, id)
		}
	}
	return connected
}

// instanceListPaging reads the page and limit query params for the instance
// list. The limit is clamped to 1..500 and defaults to 100.
func instanceListPaging(c echo.Context) (limit, offset int) {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ = strconv.Atoi(c.QueryParam("limit"))

	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 500)
	page = min(max(page, 1), math.MaxInt32) // a larger page overflows the offset

	return limit, (page - 1) * limit
}

// instanceRespWithSession converts a stored instance to its response form and
// overlays the live state of its in-memory session, when one exists.
func instanceRespWithSession(inst model.Instance, sessions map[string]*model.Session) model.InstanceResp {
	resp := model.ToResponse(inst)

	session, found := sessions[inst.InstanceID]
	if found {
		resp.IsConnected = session.IsConnected
		resp.JID = session.JID
		if resp.IsConnected {
			resp.Status = "online"
		}
	}
	resp.ExistsInWhatsmeow = found

	return resp
}

// POST /logout/:instanceId
func Logout(c echo.Context) error {
	instanceID := c.Param("instanceId")

	confirmed, err := service.DeleteSession(instanceID)
	if errors.Is(err, service.ErrSessionNotFound) {
		return ErrorResponse(c, 404, "Session not found", "SESSION_NOT_FOUND", err.Error())
	}
	if err != nil {
		return ErrorResponse(c, 500, "Failed to log out", "LOGOUT_FAILED", err.Error())
	}
	endPairing(instanceID)

	message := "Logged out successfully"
	if !confirmed {
		message = "Logged out, but WhatsApp did not answer. Remove the linked device on your phone too"
	}
	return SuccessResponse(c, 200, message, map[string]any{
		"instanceId": instanceID,
		"confirmed":  confirmed,
	})
}

// DELETE /instances/:instanceId
func DeleteInstance(c echo.Context) error {
	instanceID := c.Param("instanceId")

	err := service.DeleteInstance(instanceID)
	if err != nil {
		// Instance not found
		if errors.Is(err, service.ErrInstanceNotFound) {
			return ErrorResponse(c, 404,
				"Instance not found",
				"INSTANCE_NOT_FOUND",
				err.Error(),
			)
		}

		// Instance still connected / not yet logged out
		if errors.Is(err, service.ErrInstanceStillConnected) {
			return ErrorResponse(c, 400,
				"Instance is still connected. Please logout first.",
				"INSTANCE_STILL_CONNECTED",
				err.Error(),
			)
		}

		// Other error (DB / internal)
		return ErrorResponse(c, 500,
			"Failed to delete instance",
			"DELETE_INSTANCE_FAILED",
			err.Error(),
		)
	}

	endPairing(instanceID)
	return SuccessResponse(c, 200, "Instance deleted successfully", map[string]any{
		"instanceId": instanceID,
	})
}

// PATCH /instances/:instanceId
func UpdateInstanceFields(c echo.Context) error {
	instanceID := c.Param("instanceId")

	var req model.UpdateInstanceFieldsRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	// Validate at least one field is provided
	if req.Used == nil && req.Description == nil && req.Circle == nil {
		return ErrorResponse(c, http.StatusBadRequest, "At least one field (used, description, or circle) must be provided", "NO_FIELDS", "")
	}

	if problem := tooLong(optionalField("circle", req.Circle, maxCircle)); problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	err := model.UpdateInstanceFields(instanceID, &req)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrorResponse(c, http.StatusNotFound, "Instance not found", "INSTANCE_NOT_FOUND", "")
		}
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to update instance", "UPDATE_FAILED", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Instance updated successfully", map[string]any{
		"instanceId": instanceID,
	})
}
