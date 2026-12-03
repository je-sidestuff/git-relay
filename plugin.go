package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"representable"
)

// This file is git-relay's side of the UFA external plug-in contract
// (AI-evo1-spiral docs/PluginSubApps.md and docs/PluginTrust.md): a hello over
// representable, /ui-manifest.json with an ETag, an icon, and a UI that works
// under a base path and in the sandboxed tier (opaque origin, no cookies, no
// storage).

const (
	reconnectInterval = 5 * time.Second
	maxEvents         = 50
	pluginVersion     = "1"
)

// iconSVG is the manifest icon: two arrows relaying between a repo and its
// remote. Its colours are its own, since the host shows it as an <img>.
const iconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8h14m-4-4 4 4-4 4" stroke="#3366ff"/><path d="M20 16H6m4-4-4 4 4 4" stroke="#ff9900"/></svg>`

// Status is what the page shows besides the events.
type Status struct {
	Repo       string    `json:"repo"`
	Configured bool      `json:"configured"`
	LastSync   time.Time `json:"last_sync"`
	LastError  string    `json:"last_error"`
	Syncs      int       `json:"syncs"`
	PollSecs   int       `json:"poll_seconds"`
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

func manifest(appID string) representable.UIManifest {
	return representable.UIManifest{
		ManifestVersion: representable.UIManifestVersion,
		AppID:           appID,
		DisplayName:     "Git Relay",
		ShortName:       "Relay",
		Entry:           "./",
		Icon:            "." + representable.PluginIconPath,
		Order:           110,
		Version:         pluginVersion,
	}
}

// statePlaceholder is where index.html takes its state from. The page is
// served with its state rather than fetching it: a sandboxed page's fetches
// carry no cookies, so behind a cookie login in front of agent-coordinator
// they never arrive, while the frame's own navigation does.
const statePlaceholder = "/*STATE*/null"

func withState(page []byte, s State) []byte {
	js, err := json.Marshal(s) // escapes <, > and &, so safe inside <script>
	if err != nil {
		return page
	}
	return bytes.Replace(page, []byte(statePlaceholder), js, 1)
}

// connectLoop keeps a representable connection to local-representative,
// sending the plug-in hello after every (re)connect. The connection is the
// liveness signal: while it is down LR shows this plug-in offline.
func connectLoop(addr, appID, httpPort string, devMode bool) {
	for {
		c, err := representable.Connect(addr, appID, representable.Mode(devMode), 3*time.Second)
		if err != nil {
			time.Sleep(reconnectInterval)
			continue
		}
		log.Printf("connected to local-representative at %s as %q", addr, appID)
		c.SendPluginHello(representable.PluginHello{
			AppID:       appID,
			DisplayName: manifest(appID).DisplayName,
			HTTPPort:    httpPort,
			DevMode:     devMode,
		})
		<-c.DisconnectCh()
		log.Printf("disconnected from local-representative at %s; retrying every %s", addr, reconnectInterval)
		time.Sleep(reconnectInterval)
	}
}

func lrAddr(host, port string) string { return net.JoinHostPort(host, port) }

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
