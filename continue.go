package populate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// progress maps a seeder name to the IDs of its finished steps.
type progress map[string]map[string]bool

// clone returns a copy that the caller may change.
func (p progress) clone() progress {
	copied := progress{}
	for seeder, steps := range p {
		copied[seeder] = map[string]bool{}
		for id := range steps {
			copied[seeder][id] = true
		}
	}

	return copied
}

// store is the continue file of one command target.
type store struct{ path string }

// newStore returns the store for the file that key names inside dir. The key
// is cleaned so that a seeder name cannot leave the directory.
func newStore(dir, key string) *store {
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}

		return '_'
	}, key)

	return &store{path: filepath.Join(dir, clean+".json")}
}

// load reads the saved progress. A missing file is an empty progress; a file
// that cannot be read or parsed is an [ErrContinue] error.
func (s *store) load() (progress, error) {
	contents, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return progress{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrContinue, err)
	}
	saved := progress{}
	if err := json.Unmarshal(contents, &saved); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrContinue, err)
	}

	return saved, nil
}

// save writes the progress through a temporary file, so a crash never leaves a
// half-written file behind.
func (s *store) save(done progress) error {
	contents, _ := json.Marshal(done) // a map of booleans always marshals
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("populate: writing continue file: %w", err)
	}
	temp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return fmt.Errorf("populate: writing continue file: %w", err)
	}
	_, err = temp.Write(contents)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), s.path)
	}
	if err != nil {
		_ = os.Remove(temp.Name())

		return fmt.Errorf("populate: writing continue file: %w", err)
	}

	return nil
}

// remove deletes the file after a run finished. A missing file is fine.
func (s *store) remove() error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("populate: removing continue file: %w", err)
	}

	return nil
}
