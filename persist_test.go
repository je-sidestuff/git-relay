package main

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRepo(t *testing.T) {
	old := stateFile
	defer func() { stateFile = old }()
	stateFile = filepath.Join(t.TempDir(), "sub", "state.json")

	if got, err := loadSavedRepo(); err != nil || got != "" {
		t.Fatalf("missing file: got %q, %v", got, err)
	}
	if err := saveRepo("/some/repo"); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSavedRepo(); err != nil || got != "/some/repo" {
		t.Fatalf("got %q, %v", got, err)
	}
}
