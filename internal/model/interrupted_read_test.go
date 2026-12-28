package model_test

import (
	"errors"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/model"
	"charon/internal/model/warming"

	"github.com/google/uuid"
)

// A connection that breaks while the rows are read must give an error. Without
// one, the caller takes the short list for the complete one.
func TestInterruptedReadReturnsAnError(t *testing.T) {
	reads := map[string]func() error{
		"ListUsers":              func() error { _, err := model.ListUsers(); return err },
		"GetUserInstances":       func() error { _, err := model.GetUserInstances(1); return err },
		"GetInstanceUsers":       func() error { _, err := model.GetInstanceUsers("a"); return err },
		"GetUserInstanceCircles": func() error { _, err := model.GetUserInstanceCircles(1); return err },
		"GetConversationHistory": func() error { _, err := warming.GetConversationHistory(uuid.New(), 10); return err },
		"GetAllWarmingScripts":   func() error { _, err := warming.GetAllWarmingScripts("", "", 1, true); return err },
		"GetAllWarmingTemplates": func() error { _, err := warming.GetAllWarmingTemplates("", 1, true); return err },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			dbtest.InterruptReads(t, "SELECT")
			if err := read(); !errors.Is(err, dbtest.ErrInterrupted) {
				t.Errorf("error = %v, want %v", err, dbtest.ErrInterrupted)
			}
		})
	}
}
