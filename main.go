package main

import (
	"embed"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
)

// frontend is embedded so the binary can be deployed anywhere (LR copies a
// plug-in's binary to /AI-evo1-dev/plugin/<app-id>) and still serve its page.
//
//go:embed frontend
var frontend embed.FS

const (
	httpPort = "8080"
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins for development
		},
	}
	clients   = make(map[*websocket.Conn]bool)
	clientsMu sync.Mutex
	broadcast = make(chan Event)
)

type Event struct {
	Type      string    `json:"type"` // "pull" or "push"
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message"`
}

func broadcastEvent(event Event) {
	recordEvent(event)
	clientsMu.Lock()
	defer clientsMu.Unlock()

	message, _ := json.Marshal(event)
	for client := range clients {
		err := client.WriteMessage(websocket.TextMessage, message)
		if err != nil {
			log.Printf("WebSocket error: %v", err)
			client.Close()
			delete(clients, client)
		}
	}
}

// handleBroadcast listens for events and broadcasts them
func handleBroadcast() {
	for event := range broadcast {
		broadcastEvent(event)
	}
}

// handleWebSocket handles WebSocket connections
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	clientsMu.Lock()
	clients[conn] = true
	clientsMu.Unlock()

	log.Printf("New WebSocket client connected")

	// Keep connection alive and handle disconnection
	defer func() {
		clientsMu.Lock()
		delete(clients, conn)
		clientsMu.Unlock()
		conn.Close()
		log.Printf("WebSocket client disconnected")
	}()

	// Read messages (just to detect disconnection)
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

// routes is the app's HTTP surface. Every URL the page uses is relative, so
// it works at any base path, behind a proxy or not.
func routes() http.Handler {
	r := mux.NewRouter()

	r.HandleFunc("/api/ws", handleWebSocket)
	r.HandleFunc("/api/state", handleState)
	r.HandleFunc("/api/repo", handleSetRepo)
	r.HandleFunc("/api/dials", handleDials)
	r.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		page, err := frontend.ReadFile("frontend/index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(withState(page, snapshot()))
	})
	return r
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	port := flag.String("port", envOr("GIT_RELAY_PORT", httpPort), "HTTP port to listen on (or $GIT_RELAY_PORT)")
	repo := flag.String("repo", os.Getenv("GIT_RELAY_REPO"), "path of the git repository to relay (or $GIT_RELAY_REPO, or the first argument)")
	state := flag.String("state-file", envOr("GIT_RELAY_STATE", defaultStateFile()), "file remembering the repository chosen on the page (or $GIT_RELAY_STATE)")
	pushFlag := flag.Int("push-seconds", envDial("GIT_RELAY_PUSH_SECONDS", defaultPushSecs), "seconds between commit/push checks (or $GIT_RELAY_PUSH_SECONDS)")
	pullFlag := flag.Int("pull-seconds", envDial("GIT_RELAY_PULL_SECONDS", defaultPullSecs), "seconds between fetch/pull checks (or $GIT_RELAY_PULL_SECONDS)")
	flag.Parse()
	stateFile = *state

	// The intervals saved from the page win over the flags and environment.
	push, pull := *pushFlag, *pullFlag
	if validDial(push) != nil {
		push = defaultPushSecs
	}
	if validDial(pull) != nil {
		pull = defaultPullSecs
	}
	if saved, err := loadPersisted(); err == nil {
		if validDial(saved.PushSecs) == nil {
			push = saved.PushSecs
		}
		if validDial(saved.PullSecs) == nil {
			pull = saved.PullSecs
		}
	}

	repoPath := *repo
	if flag.NArg() > 0 {
		repoPath = flag.Arg(0)
	}

	stateMu.Lock()
	status = Status{}
	stateMu.Unlock()
	_ = setDials(push, pull)

	go handleBroadcast()

	// The monitor runs in the background: a missing or bad repository must
	// not take the UI down, since the page is where it is reported and
	// where a repository is chosen when none was given.
	// Precedence: an explicit repository, then the one remembered from the
	// page, then none. An invalid path is logged and skipped.
	adopted := false
	if repoPath != "" {
		if err := setRepo(repoPath); err != nil {
			log.Printf("ignoring configured repository %q: %v", repoPath, err)
		} else {
			adopted = true
		}
	}
	if !adopted {
		saved, err := loadSavedRepo()
		if err != nil {
			log.Printf("ignoring state file: %v", err)
		} else if saved != "" {
			if err := setRepo(saved); err != nil {
				log.Printf("ignoring saved repository %q: %v", saved, err)
			} else {
				adopted = true
			}
		}
	}
	if !adopted {
		log.Print("no repository configured: choose one on the page")
	}

	log.Printf("git-relay listening on http://localhost:%s", *port)
	log.Fatal(http.ListenAndServe(":"+*port, routes()))
}
