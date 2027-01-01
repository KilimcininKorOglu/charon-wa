package warming

import (
	"charon/database"
	"fmt"

	"github.com/google/uuid"
)

// ownerMayUseInstances is the SQL condition for a row of warming_rooms whose
// owner may send from every instance of the room. It applies the rules of the
// API's RequireInstanceAccess: an admin reaches every instance, a user the
// assigned ones, and a viewer, an inactive or a deleted account none. The
// receiver of an auto-reply room is a person, so its instance is empty.
const ownerMayUseInstances = `EXISTS (
			SELECT 1 FROM users u
			WHERE u.id = warming_rooms.created_by
			  AND u.is_active
			  AND (u.role = 'admin' OR (u.role = 'user' AND NOT EXISTS (
				SELECT 1 FROM (VALUES (warming_rooms.sender_instance_id), (warming_rooms.receiver_instance_id)) AS needed(instance_id)
				WHERE needed.instance_id <> ''
				  AND NOT EXISTS (
					SELECT 1 FROM user_instances ui
					WHERE ui.user_id = u.id AND ui.instance_id = needed.instance_id)))))`

// OwnerMayUseInstances reports whether the owner of the room may send from its
// instances.
func OwnerMayUseInstances(id string) (bool, error) {
	roomID, err := uuid.Parse(id)
	if err != nil {
		return false, fmt.Errorf("invalid room ID format: %w", err)
	}
	var allowed bool
	err = database.AppDB.QueryRow(`SELECT `+ownerMayUseInstances+` FROM warming_rooms WHERE id = $1`, roomID).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("failed to check the access of the room owner: %w", err)
	}
	return allowed, nil
}

// GetDueRoom reads a room that the worker is about to run. It returns nil when the
// room must not run now, for example after a pause, or when another worker ran it.
func GetDueRoom(roomID uuid.UUID) (*WarmingRoom, error) {
	var due bool
	err := database.AppDB.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM warming_rooms
			WHERE id = $1 AND status = 'ACTIVE' AND next_run_at <= NOW())`, roomID).Scan(&due)
	if err != nil {
		return nil, fmt.Errorf("failed to check whether the room is due: %w", err)
	}
	if !due {
		return nil, nil
	}
	allowed, err := OwnerMayUseInstances(roomID.String())
	if err != nil || !allowed {
		return nil, err
	}
	return GetWarmingRoomByID(roomID.String())
}

// PauseRoomsWithoutAccess pauses the active rooms whose owner may no longer use
// their instances and returns their number. Such a room does not send anyway;
// the pause shows that to its owner.
func PauseRoomsWithoutAccess() (int64, error) {
	result, err := database.AppDB.Exec(`
		UPDATE warming_rooms
		SET status = 'PAUSED', next_run_at = NULL, updated_at = NOW()
		WHERE status = 'ACTIVE' AND NOT ` + ownerMayUseInstances)
	if err != nil {
		return 0, fmt.Errorf("failed to pause rooms without access: %w", err)
	}
	return result.RowsAffected()
}
