package warming

import (
	"charon/database"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// WarmingTemplate represents warming_templates table
type WarmingTemplate struct {
	ID        int64
	Category  string
	Name      string
	Structure json.RawMessage // JSONB stored as raw JSON
	CreatedBy sql.NullInt64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// WarmingTemplateResponse for JSON response
type WarmingTemplateResponse struct {
	ID        int64           `json:"id"`
	Category  string          `json:"category"`
	Name      string          `json:"name"`
	Structure json.RawMessage `json:"structure"`
	CreatedBy *int64          `json:"createdBy,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// CreateWarmingTemplateRequest for POST request
type CreateWarmingTemplateRequest struct {
	Category  string          `json:"category"`
	Name      string          `json:"name"`
	Structure json.RawMessage `json:"structure"`
}

// UpdateWarmingTemplateRequest for PUT request
type UpdateWarmingTemplateRequest struct {
	Category  string          `json:"category"`
	Name      string          `json:"name"`
	Structure json.RawMessage `json:"structure"`
}

// CreateWarmingTemplate inserts new template
func CreateWarmingTemplate(req *CreateWarmingTemplateRequest, userID int64) (*WarmingTemplate, error) {
	query := `
		INSERT INTO warming_templates (category, name, structure, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		RETURNING id, category, name, structure, created_by, created_at, updated_at
	`

	template := &WarmingTemplate{}
	err := database.AppDB.QueryRow(
		query,
		req.Category,
		req.Name,
		req.Structure,
		userID,
	).Scan(
		&template.ID,
		&template.Category,
		&template.Name,
		&template.Structure,
		&template.CreatedBy,
		&template.CreatedAt,
		&template.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create warming template: %w", err)
	}

	return template, nil
}

// GetAllWarmingTemplates returns one page of the templates that the user can see, with
// the number of all matches. An admin sees every template, another user also the
// shared ones. An empty category does not filter.
func GetAllWarmingTemplates(category string, userID int64, isAdmin bool, limit, offset int) ([]WarmingTemplate, int, error) {
	var total int
	if err := database.AppDB.QueryRow(`
		SELECT COUNT(*) FROM warming_templates
		WHERE ($1 OR created_by = $2 OR created_by IS NULL)
		  AND ($3::text = '' OR category = $3)
	`, isAdmin, userID, category).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count warming templates: %w", err)
	}

	// Users can give their templates the same name, so the ID keeps the pages stable.
	rows, err := database.AppDB.Query(`
		SELECT id, category, name, structure, created_by, created_at, updated_at
		FROM warming_templates
		WHERE ($1 OR created_by = $2 OR created_by IS NULL)
		  AND ($3::text = '' OR category = $3)
		ORDER BY category, name, id LIMIT $4 OFFSET $5
	`, isAdmin, userID, category, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query warming templates: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var templates []WarmingTemplate
	for rows.Next() {
		var template WarmingTemplate
		err := rows.Scan(
			&template.ID,
			&template.Category,
			&template.Name,
			&template.Structure,
			&template.CreatedBy,
			&template.CreatedAt,
			&template.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan warming template: %w", err)
		}
		templates = append(templates, template)
	}

	return templates, total, rows.Err()
}

// GetWarmingTemplateByID retrieves single template by ID
func GetWarmingTemplateByID(id int64) (*WarmingTemplate, error) {
	query := `
		SELECT id, category, name, structure, created_by, created_at, updated_at
		FROM warming_templates
		WHERE id = $1
	`

	template := &WarmingTemplate{}
	err := database.AppDB.QueryRow(query, id).Scan(
		&template.ID,
		&template.Category,
		&template.Name,
		&template.Structure,
		&template.CreatedBy,
		&template.CreatedAt,
		&template.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("warming template not found")
		}
		return nil, fmt.Errorf("failed to get warming template: %w", err)
	}

	return template, nil
}

// UpdateWarmingTemplate updates existing template
func UpdateWarmingTemplate(id int64, req *UpdateWarmingTemplateRequest) error {
	query := `
		UPDATE warming_templates
		SET category = $1, name = $2, structure = $3, updated_at = NOW()
		WHERE id = $4
	`

	result, err := database.AppDB.Exec(
		query,
		req.Category,
		req.Name,
		req.Structure,
		id,
	)
	if err != nil {
		return fmt.Errorf("failed to update warming template: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("warming template not found")
	}

	return nil
}

// DeleteWarmingTemplate deletes template by ID
func DeleteWarmingTemplate(id int64) error {
	query := `DELETE FROM warming_templates WHERE id = $1`

	result, err := database.AppDB.Exec(query, id)
	if err != nil {
		return fmt.Errorf("failed to delete warming template: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("warming template not found")
	}

	return nil
}

// ToWarmingTemplateResponse converts WarmingTemplate to response format
func ToWarmingTemplateResponse(template WarmingTemplate) WarmingTemplateResponse {
	resp := WarmingTemplateResponse{
		ID:        template.ID,
		Category:  template.Category,
		Name:      template.Name,
		Structure: template.Structure,
		CreatedAt: template.CreatedAt,
		UpdatedAt: template.UpdatedAt,
	}

	if template.CreatedBy.Valid {
		createdBy := template.CreatedBy.Int64
		resp.CreatedBy = &createdBy
	}

	return resp
}
