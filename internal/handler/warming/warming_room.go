package warming

import (
	"errors"
	"net/http"
	"strings"

	"charon/config"
	"charon/internal/handler"
	warmingModel "charon/internal/model/warming"
	"charon/internal/service"
	warmingService "charon/internal/service/warming"

	"github.com/labstack/echo/v4"
)

// CreateWarmingRoom handles POST /warming/rooms
func CreateWarmingRoom(c echo.Context) error {
	// 0 is a valid temperature, so only a missing one gets the default.
	req := warmingModel.CreateWarmingRoomRequest{AITemperature: config.AIDefaultTemperature}
	if err := c.Bind(&req); err != nil {
		return handler.ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	cl, errResp := requireCaller(c)
	if errResp != nil {
		return errResp
	}

	room, err := warmingService.CreateWarmingRoomService(&req, cl.UserID, cl.IsAdmin)
	if err != nil {
		return mapServiceError(c, err, roomValidationRules(), "Failed to create room", "CREATE_FAILED")
	}

	resp := warmingModel.ToWarmingRoomResponse(*room)
	return handler.SuccessResponse(c, http.StatusOK, "Room created successfully", resp)
}

// roomValidationRules maps the room service's validation failures onto HTTP
// responses.
func roomValidationRules() []errorRule {
	return []errorRule{
		{sentinel: warmingService.ErrRoomNameRequired, status: http.StatusBadRequest, code: "NAME_REQUIRED"},
		{sentinel: warmingService.ErrRoomSenderRequired, status: http.StatusBadRequest, code: "SENDER_REQUIRED"},
		{sentinel: warmingService.ErrRoomReceiverRequired, status: http.StatusBadRequest, code: "RECEIVER_REQUIRED"},
		{sentinel: warmingService.ErrRoomScriptRequired, status: http.StatusBadRequest, code: "SCRIPT_REQUIRED"},
		{sentinel: warmingService.ErrRoomIntervalInvalid, status: http.StatusBadRequest, code: "INTERVAL_INVALID"},
		{sentinel: warmingService.ErrRoomSameInstance, status: http.StatusBadRequest, code: "SAME_INSTANCE"},
		{substring: "script not found", status: http.StatusNotFound, message: "Script not found", code: "SCRIPT_NOT_FOUND"},
		numberInUseRule,
		roomNotFoundRule,
		instanceAccessRule,
		{sentinel: warmingService.ErrRoomInstanceNotFound, status: http.StatusNotFound, code: "INSTANCE_NOT_FOUND"},
	}
}

var (
	instanceAccessRule = errorRule{sentinel: warmingService.ErrRoomInstanceAccess, status: http.StatusForbidden, message: "The owner of the room has no access to its WhatsApp account", code: "FORBIDDEN"}
	roomNotFoundRule   = errorRule{sentinel: warmingService.ErrRoomNotFound, status: http.StatusNotFound, message: "Room not found", code: "NOT_FOUND"}
	numberInUseRule    = errorRule{sentinel: warmingModel.ErrNumberInUse, status: http.StatusConflict, message: "Another active room already uses this number", code: "NUMBER_IN_USE"}
)

// GetAllWarmingRooms handles GET /warming/rooms
func GetAllWarmingRooms(c echo.Context) error {
	status := c.QueryParam("status")

	// Extract user context from session
	userID, ok := c.Get("user_id").(int64)
	if !ok {
		return handler.ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	role, ok := c.Get("role").(string)
	if !ok {
		role = "user"
	}
	isAdmin := role == "admin"

	rooms, err := warmingService.GetAllWarmingRoomsService(status, userID, isAdmin)
	if err != nil {
		if strings.Contains(err.Error(), "invalid status") {
			return handler.ErrorResponse(c, http.StatusBadRequest, err.Error(), "INVALID_STATUS", "")
		}
		return handler.ErrorResponse(c, http.StatusInternalServerError, "Failed to get rooms", "GET_FAILED", err.Error())
	}

	var responses []warmingModel.WarmingRoomResponse
	for _, room := range rooms {
		responses = append(responses, warmingModel.ToWarmingRoomResponse(room))
	}

	return handler.SuccessResponse(c, http.StatusOK, "Rooms retrieved successfully", map[string]any{
		"total": len(responses),
		"rooms": responses,
	})
}

// checkRoomOwnership verifies the caller owns the room (admin bypass)
func checkRoomOwnership(c echo.Context, roomID string) error {
	userID, ok := c.Get("user_id").(int64)
	if !ok {
		return handler.ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}
	role, _ := c.Get("role").(string)
	if role == "admin" {
		return nil
	}
	isOwner, err := warmingModel.CheckRoomOwnership(roomID, userID)
	if err != nil || !isOwner {
		return handler.ErrorResponse(c, http.StatusForbidden, "You don't have permission to access this room", "FORBIDDEN", "")
	}
	return nil
}

// GetWarmingRoomByID handles GET /warming/rooms/:id
func GetWarmingRoomByID(c echo.Context) error {
	id := c.Param("id")

	if err := checkRoomOwnership(c, id); err != nil {
		return err
	}

	room, err := warmingService.GetWarmingRoomByIDService(id)
	if err != nil {
		if errors.Is(err, warmingService.ErrRoomNotFound) {
			return handler.ErrorResponse(c, http.StatusNotFound, "Room not found", "NOT_FOUND", "")
		}
		return handler.ErrorResponse(c, http.StatusInternalServerError, "Failed to get room", "GET_FAILED", err.Error())
	}

	resp := warmingModel.ToWarmingRoomResponse(*room)
	return handler.SuccessResponse(c, http.StatusOK, "Room retrieved successfully", resp)
}

// UpdateWarmingRoom handles PUT /warming/rooms/:id
func UpdateWarmingRoom(c echo.Context) error {
	id := c.Param("id")

	if err := checkRoomOwnership(c, id); err != nil {
		return err
	}

	room, err := warmingService.GetWarmingRoomByIDService(id)
	if err != nil {
		return mapServiceError(c, err, roomValidationRules(), "Failed to update room", "UPDATE_FAILED")
	}
	req := room.UpdateRequest()
	if err := c.Bind(&req); err != nil {
		return handler.ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	userID, _ := c.Get("user_id").(int64)
	role, _ := c.Get("role").(string)
	isAdmin := role == "admin"

	if err := warmingService.UpdateWarmingRoomService(room, &req, userID, isAdmin); err != nil {
		return mapServiceError(c, err, roomValidationRules(), "Failed to update room", "UPDATE_FAILED")
	}

	return handler.SuccessResponse(c, http.StatusOK, "Room updated successfully", map[string]any{
		"id": id,
	})
}

// DeleteWarmingRoom handles DELETE /warming/rooms/:id
func DeleteWarmingRoom(c echo.Context) error {
	id := c.Param("id")

	if err := checkRoomOwnership(c, id); err != nil {
		return err
	}

	err := warmingService.DeleteWarmingRoomService(id)
	if err != nil {
		if errors.Is(err, warmingService.ErrRoomNotFound) {
			return handler.ErrorResponse(c, http.StatusNotFound, "Room not found", "NOT_FOUND", "")
		}
		return handler.ErrorResponse(c, http.StatusInternalServerError, "Failed to delete room", "DELETE_FAILED", err.Error())
	}

	// Cleanup auto-reply state for deleted room
	service.CleanupReplyTime(id)

	return handler.SuccessResponse(c, http.StatusOK, "Room deleted successfully", map[string]any{
		"id": id,
	})
}

// UpdateRoomStatus handles PATCH /warming/rooms/:id/status
func UpdateRoomStatus(c echo.Context) error {
	id := c.Param("id")

	if err := checkRoomOwnership(c, id); err != nil {
		return err
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := c.Bind(&req); err != nil {
		return handler.ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	err := warmingService.UpdateRoomStatusService(id, req.Status)
	if err != nil {
		return mapServiceError(c, err, []errorRule{
			roomNotFoundRule,
			numberInUseRule,
			instanceAccessRule,
			{substring: "invalid status", status: http.StatusBadRequest, code: "INVALID_STATUS"},
			{substring: "already in", status: http.StatusConflict, code: "ALREADY_IN_STATUS"},
		}, "Failed to update room status", "UPDATE_STATUS_FAILED")
	}

	// Clear auto-reply cooldown when room leaves ACTIVE state so a later
	// restart does not inherit stale per-message throttling.
	if req.Status == "FINISHED" || req.Status == "STOPPED" || req.Status == "PAUSED" {
		service.CleanupReplyTime(id)
	}

	return handler.SuccessResponse(c, http.StatusOK, "Room status updated successfully", map[string]any{
		"id":     id,
		"status": req.Status,
	})
}

// RestartWarmingRoom handles POST /warming/rooms/:id/restart
func RestartWarmingRoom(c echo.Context) error {
	id := c.Param("id")

	if err := checkRoomOwnership(c, id); err != nil {
		return err
	}

	err := warmingService.RestartRoomService(id)
	if err != nil {
		return mapServiceError(c, err, []errorRule{roomNotFoundRule, numberInUseRule, instanceAccessRule}, "Failed to restart room", "RESTART_FAILED")
	}

	// Reset auto-reply cooldown so the restarted room starts fresh.
	service.CleanupReplyTime(id)

	return handler.SuccessResponse(c, http.StatusOK, "Room restarted successfully", map[string]any{
		"id":               id,
		"current_sequence": 0,
		"status":           "ACTIVE",
	})
}
