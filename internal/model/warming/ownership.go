package warming

import (
	"database/sql"
	"errors"

	"charon/database"

	"github.com/google/uuid"
)

// isOwner reports whether the query, which selects the owner of a record, returns the
// user. A missing record and one without an owner belong to nobody. The error is
// always the one of a failed query.
func isOwner(query string, id any, userID int64) (bool, error) {
	var ownerID sql.NullInt64
	err := database.AppDB.QueryRow(query, id).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return ownerID.Valid && ownerID.Int64 == userID, nil
}

// CheckScriptOwnership reports whether the script belongs to the user.
func CheckScriptOwnership(scriptID int, userID int64) (bool, error) {
	return isOwner("SELECT created_by FROM warming_scripts WHERE id = $1", scriptID, userID)
}

// CheckTemplateOwnership reports whether the template belongs to the user.
func CheckTemplateOwnership(templateID int64, userID int64) (bool, error) {
	return isOwner("SELECT created_by FROM warming_templates WHERE id = $1", templateID, userID)
}

// CheckRoomOwnership reports whether the room belongs to the user. An invalid ID
// names no room.
func CheckRoomOwnership(roomID string, userID int64) (bool, error) {
	id, err := uuid.Parse(roomID)
	if err != nil {
		return false, nil
	}
	return isOwner("SELECT created_by FROM warming_rooms WHERE id = $1", id, userID)
}
