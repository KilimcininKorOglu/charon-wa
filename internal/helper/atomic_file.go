package helper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// StagedFile is complete on the disk under a temporary name. Commit or Discard ends it.
type StagedFile struct{ temporary, path string }

// StageFile writes the new content of a file and leaves the old file in place. Only the
// owner can access the file. The caller builds the path from fixed names and its own IDs.
func StageFile(path string, data []byte) (*StagedFile, error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".upload-*") // mode 0600
	if err != nil {
		return nil, fmt.Errorf("failed to create a temporary file: %w", err)
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	staged := &StagedFile{temporary: file.Name(), path: path}
	if err != nil {
		return nil, fmt.Errorf("failed to write the file: %w", errors.Join(err, staged.Discard()))
	}
	return staged, nil
}

// Commit replaces the old file in one step, so a reader gets the old or the new content.
func (s *StagedFile) Commit() error {
	if err := os.Rename(s.temporary, s.path); err != nil {
		return fmt.Errorf("failed to replace the file: %w", errors.Join(err, s.Discard()))
	}
	return nil
}

// Discard removes the new content.
func (s *StagedFile) Discard() error {
	return os.Remove(s.temporary)
}

// WriteFileAtomic replaces the file in one step. A failed write leaves the old file.
func WriteFileAtomic(path string, data []byte) error {
	staged, err := StageFile(path, data)
	if err != nil {
		return err
	}
	return staged.Commit()
}
