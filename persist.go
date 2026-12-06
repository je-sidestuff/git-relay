package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// The repository and the two sync dials chosen on the page are remembered
// between launches in a small JSON state file. Its path is --state-file, else
// $GIT_RELAY_STATE, else <user config dir>/git-relay/state.json
// (~/.config/git-relay/state.json).

type persistedState struct {
	Repo     string `json:"repo"`
	PushSecs int    `json:"push_seconds,omitempty"`
	PullSecs int    `json:"pull_seconds,omitempty"`
}

// stateFile is the resolved path of the state file; "" disables persistence.
var stateFile string

func defaultStateFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "git-relay", "state.json")
}

// loadPersisted returns the saved state, or the zero value when there is none.
func loadPersisted() (persistedState, error) {
	var s persistedState
	if stateFile == "" {
		return s, nil
	}
	data, err := os.ReadFile(stateFile)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return persistedState{}, fmt.Errorf("parse %s: %w", stateFile, err)
	}
	return s, nil
}

// savePersisted writes the state atomically.
func savePersisted(s persistedState) error {
	if stateFile == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := stateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, stateFile)
}

// loadSavedRepo returns the saved repository path, or "" when there is none.
func loadSavedRepo() (string, error) {
	s, err := loadPersisted()
	return s.Repo, err
}

// saveRepo remembers the repository path, keeping the saved dials.
func saveRepo(path string) error {
	s, err := loadPersisted()
	if err != nil {
		s = persistedState{} // unreadable state is replaced
	}
	s.Repo = path
	return savePersisted(s)
}

// saveDials remembers the dials, keeping the saved repository.
func saveDials(push, pull int) error {
	s, err := loadPersisted()
	if err != nil {
		s = persistedState{}
	}
	s.PushSecs, s.PullSecs = push, pull
	return savePersisted(s)
}
