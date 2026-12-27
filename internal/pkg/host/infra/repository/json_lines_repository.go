package repository

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// JSONLinesRepository stores entries in a file as one JSON object per line.
type JSONLinesRepository[T any] struct{}

func NewJSONLinesRepository[T any]() *JSONLinesRepository[T] {
	return &JSONLinesRepository[T]{}
}

// Append adds an entry to the end of the file, creating the file and its parent
// directory if needed. The entry has been synced to disk when Append returns.
func (t *JSONLinesRepository[T]) Append(filePath string, entry T) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("failed to marshal entry: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(filePath), 0700); err != nil {
		return fmt.Errorf("failed to create entry directory: %w", err)
	}

	file, err := os.OpenFile(filePath, os.O_SYNC|os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", filePath, err)
	}

	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()

		return fmt.Errorf("failed to append to file %s: %w", filePath, err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close file %s: %w", filePath, err)
	}

	return nil
}

// Load returns the entries in the order they were appended. Lines that cannot be
// decoded are skipped, because the last one is cut short if Solo is killed while
// writing it. A missing file has no entries.
func (t *JSONLinesRepository[T]) Load(filePath string) ([]T, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}

		return nil, fmt.Errorf("failed to read file %s: %w", filePath, err)
	}

	var entries []T

	for line := range bytes.Lines(data) {
		var entry T
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}

		entries = append(entries, entry)
	}

	return entries, nil
}
