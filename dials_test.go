package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSetDialsValidates(t *testing.T) {
	op, ol := getDials()
	defer setDials(op, ol)
	if err := setDials(0, 10); err == nil {
		t.Fatal("0s push accepted")
	}
	if err := setDials(10, maxDialSecs+1); err == nil {
		t.Fatal("huge pull accepted")
	}
	if err := setDials(5, 60); err != nil {
		t.Fatal(err)
	}
	if p, l := getDials(); p != 5 || l != 60 {
		t.Fatalf("got %d %d", p, l)
	}
}

func TestDialsPersistKeepRepo(t *testing.T) {
	old := stateFile
	defer func() { stateFile = old }()
	stateFile = filepath.Join(t.TempDir(), "state.json")
	if err := saveRepo("/r"); err != nil {
		t.Fatal(err)
	}
	if err := saveDials(7, 90); err != nil {
		t.Fatal(err)
	}
	s, err := loadPersisted()
	if err != nil || s.Repo != "/r" || s.PushSecs != 7 || s.PullSecs != 90 {
		t.Fatalf("got %+v, %v", s, err)
	}
	if err := saveRepo("/r2"); err != nil {
		t.Fatal(err)
	}
	if s, _ = loadPersisted(); s.PushSecs != 7 || s.Repo != "/r2" {
		t.Fatalf("dials lost: %+v", s)
	}
}

func TestDue(t *testing.T) {
	now := time.Now()
	if !due(time.Time{}, 10, now) {
		t.Fatal("never-run job should be due")
	}
	if due(now.Add(-5*time.Second), 10, now) {
		t.Fatal("not yet due")
	}
	if !due(now.Add(-10*time.Second), 10, now) {
		t.Fatal("should be due")
	}
}
