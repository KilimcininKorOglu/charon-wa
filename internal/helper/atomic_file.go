package helper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic replaces the file in one step, so a reader gets the old or the new
// content, and a failed write leaves the old file. Only the owner can access the file.
// The caller builds the path from fixed names and its own IDs.
func WriteFileAtomic(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".upload-*") // mode 0600
	if err != nil {
		return fmt.Errorf("failed to create a temporary file: %w", err)
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("failed to write the file: %w", errors.Join(err, os.Remove(file.Name())))
	}
	return nil
}
