package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net"
	"net/http"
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

func handleState(w http.ResponseWriter, r *http.Request) {
	// Readable from an opaque origin; nothing private is in it.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snapshot())
}
