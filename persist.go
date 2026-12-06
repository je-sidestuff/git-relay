package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// The repository chosen on the page is remembered between launches in a small
// JSON state file. Its path is --state-file, else $GIT_RELAY_STATE, else
// <user config dir>/git-relay/state.json (~/.config/git-relay/state.json).

type persistedState struct {
	Repo string `json:"repo"`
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

// loadSavedRepo returns the saved repository path, or "" when there is none.
func loadSavedRepo() (string, error) {
	if stateFile == "" {
		return "", nil
	}
	data, err := os.ReadFile(stateFile)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var s persistedState
	if err := json.Unmarshal(data, &s); err != nil {
		return "", fmt.Errorf("parse %s: %w", stateFile, err)
	}
	return s.Repo, nil
}

// saveRepo writes the repository path atomically.
func saveRepo(path string) error {
	if stateFile == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(persistedState{Repo: path})
	if err != nil {
		return err
	}
	tmp := stateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, stateFile)
}
