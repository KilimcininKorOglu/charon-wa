package warming

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	warmingModel "charon/internal/model/warming"
)

var (
	ErrTemplateCategoryRequired = errors.New("category is required")
	ErrTemplateNameRequired     = errors.New("name is required")
	ErrTemplateStructureInvalid = errors.New("structure must be valid JSON array")
	ErrTemplateNotFound         = errors.New("warming template not found")
)

// validTemplateMessageTypes lists the message types a template line may declare.
var validTemplateMessageTypes = map[string]bool{
	"QUESTION":            true,
	"ANSWER":              true,
	"ANSWER_AND_QUESTION": true,
	"STATEMENT":           true,
	"GREETING":            true,
}

// validateTemplateLine checks one structure entry. The line number is 1-based
// so the message matches what the operator sees.
func validateTemplateLine(lineNumber int, line TemplateLine) error {
	problem := ""
	switch {
	case line.ActorRole != "ACTOR_A" && line.ActorRole != "ACTOR_B":
		problem = "actorRole must be ACTOR_A or ACTOR_B"
	case len(line.MessageOptions) == 0:
		problem = "messageOptions cannot be empty"
	case slices.ContainsFunc(line.MessageOptions, func(text string) bool { return utf8.RuneCountInString(text) > maxMessageChars }):
		problem = fmt.Sprintf("a message option can have at most %d characters", maxMessageChars)
	case !validTemplateMessageTypes[line.MessageType]:
		problem = "messageType must be QUESTION, ANSWER, ANSWER_AND_QUESTION, STATEMENT or GREETING"
	default:
		return nil
	}
	return InvalidInput(fmt.Sprintf("line %d: %s", lineNumber, problem))
}

// validateTemplatePayload validates the request fields shared by create and
// update.
func validateTemplatePayload(category, name string, structure []byte) error {
	if strings.TrimSpace(category) == "" {
		return ErrTemplateCategoryRequired
	}
	if strings.TrimSpace(name) == "" {
		return ErrTemplateNameRequired
	}

	var lines []TemplateLine
	if err := json.Unmarshal(structure, &lines); err != nil {
		return ErrTemplateStructureInvalid
	}
	if len(lines) == 0 {
		return InvalidInput("structure needs at least one line")
	}

	for i, line := range lines {
		if err := validateTemplateLine(i+1, line); err != nil {
			return err
		}
	}
	return nil
}

// isDuplicateTemplateError reports whether the database rejected the write
// because the category/name pair already exists.
func isDuplicateTemplateError(err error) bool {
	return strings.Contains(err.Error(), "unique_category_name") || strings.Contains(err.Error(), "duplicate")
}

// CreateWarmingTemplateService creates new template with validation
func CreateWarmingTemplateService(req *warmingModel.CreateWarmingTemplateRequest, userID int64) (*warmingModel.WarmingTemplate, error) {
	if err := validateTemplatePayload(req.Category, req.Name, req.Structure); err != nil {
		return nil, err
	}

	template, err := warmingModel.CreateWarmingTemplate(req, userID)
	if err != nil {
		if isDuplicateTemplateError(err) {
			return nil, fmt.Errorf("template with category '%s' and name '%s' already exists", req.Category, req.Name)
		}
		return nil, fmt.Errorf("service: %w", err)
	}

	return template, nil
}

// GetAllWarmingTemplatesService returns one page of the templates and the number of
// all matches.
func GetAllWarmingTemplatesService(category string, page, limit int, userID int64, isAdmin bool) ([]warmingModel.WarmingTemplate, int, error) {
	templates, total, err := warmingModel.GetAllWarmingTemplates(category, userID, isAdmin, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: %w", err)
	}

	return templates, total, nil
}

// GetWarmingTemplateByIDService retrieves single template by ID
func GetWarmingTemplateByIDService(id int64) (*warmingModel.WarmingTemplate, error) {
	if id <= 0 {
		return nil, errors.New("invalid template ID")
	}

	template, err := warmingModel.GetWarmingTemplateByID(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, ErrTemplateNotFound
		}
		return nil, fmt.Errorf("service: %w", err)
	}

	return template, nil
}

// UpdateWarmingTemplateService updates existing template with validation
func UpdateWarmingTemplateService(id int64, req *warmingModel.UpdateWarmingTemplateRequest) error {
	if id <= 0 {
		return errors.New("invalid template ID")
	}

	if err := validateTemplatePayload(req.Category, req.Name, req.Structure); err != nil {
		return err
	}

	err := warmingModel.UpdateWarmingTemplate(id, req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrTemplateNotFound
		}
		if isDuplicateTemplateError(err) {
			return fmt.Errorf("template with category '%s' and name '%s' already exists", req.Category, req.Name)
		}
		return fmt.Errorf("service: %w", err)
	}

	return nil
}

// DeleteWarmingTemplateService deletes template by ID
func DeleteWarmingTemplateService(id int64) error {
	if id <= 0 {
		return errors.New("invalid template ID")
	}

	err := warmingModel.DeleteWarmingTemplate(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("service: %w", err)
	}

	return nil
}
