package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// This file is git-relay's application state and the page's HTTP handlers.
// git-relay is a UFA managed application (AI-evo1-spiral
// docs/ManagedApplications.md) and knows nothing of UFA: what local-
// representative needs to manage it lives in git-relay-ufa-management. Every
// URL the page uses is relative, so it works under any base path.

const maxEvents = 50

// Status is what the page shows besides the events.
type Status struct {
	Repo       string    `json:"repo"`
	Configured bool      `json:"configured"`
	LastSync   time.Time `json:"last_sync"`
	LastError  string    `json:"last_error"`
	Syncs      int       `json:"syncs"`
	PushSecs   int       `json:"push_seconds"`
	PullSecs   int       `json:"pull_seconds"`
}

// State is the page's data: the status and the most recent events, newest first.
type State struct {
	Status Status  `json:"status"`
	Events []Event `json:"events"`
}

var (
	stateMu sync.Mutex
	status  Status
	history []Event // newest first
)

func recordEvent(e Event) {
	stateMu.Lock()
	defer stateMu.Unlock()
	history = append([]Event{e}, history...)
	if len(history) > maxEvents {
		history = history[:maxEvents]
	}
}

func recordSync(err error) {
	stateMu.Lock()
	defer stateMu.Unlock()
	status.LastSync = time.Now()
	status.Syncs++
	if err != nil {
		status.LastError = err.Error()
	} else {
		status.LastError = ""
	}
}

func snapshot() State {
	stateMu.Lock()
	defer stateMu.Unlock()
	ev := make([]Event, len(history))
	copy(ev, history)
	return State{Status: status, Events: ev}
}

// statePlaceholder is where index.html takes its state from. The page is
// served with its state, so it shows something even before a fetch or
// WebSocket succeeds (for instance behind a login proxy).
const statePlaceholder = "/*STATE*/null"

func withState(page []byte, s State) []byte {
	js, err := json.Marshal(s) // escapes <, > and &, so safe inside <script>
	if err != nil {
		return page
	}
	return bytes.Replace(page, []byte(statePlaceholder), js, 1)
}

var (
	monitorMu   sync.Mutex
	monitorStop chan struct{}
)

// setRepo validates path and (re)starts the monitor on it, stopping any
// monitor already running.
func setRepo(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("no repository path given")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := validateRepository(abs); err != nil {
		return fmt.Errorf("invalid repository path: %w", err)
	}

	monitorMu.Lock()
	defer monitorMu.Unlock()
	if monitorStop != nil {
		close(monitorStop)
	}
	stop := make(chan struct{})
	monitorStop = stop

	stateMu.Lock()
	status.Repo = abs
	status.Configured = true
	status.LastError = ""
	status.LastSync = time.Time{}
	status.Syncs = 0
	stateMu.Unlock()

	go func() {
		if err := ManageRepository(abs, broadcast, stop); err != nil {
			log.Printf("monitor stopped: %v", err)
			recordSync(err)
		}
	}()
	return nil
}

// handleSetRepo takes the repository from the page: a plain form post (works
// without script access to fetch) or JSON {"repo": "..."}. A form post is
// redirected back to the page, which shows any error.
func handleSetRepo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	var path string
	isJSON := strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	if isJSON {
		var body struct {
			Repo string `json:"repo"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		path = body.Repo
	} else {
		path = r.FormValue("repo")
	}
	err := setRepo(path)
	if err != nil {
		recordSync(err)
	} else if serr := saveRepo(snapshot().Status.Repo); serr != nil {
		log.Printf("could not remember repository: %v", serr)
	}
	if isJSON {
		w.Header().Set("Content-Type", "application/json")
		msg := ""
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			msg = err.Error()
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	// "../" from <base>/api/repo is the page, under any base path.
	http.Redirect(w, r, "../", http.StatusSeeOther)
}

func handleState(w http.ResponseWriter, r *http.Request) {
	// Readable from an opaque origin; nothing private is in it.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snapshot())
}
