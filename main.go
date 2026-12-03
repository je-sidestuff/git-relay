package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"

	"representable"
)

// frontend is embedded so the binary can be deployed anywhere (LR copies a
// plug-in's binary to /AI-evo1-dev/plugin/<app-id>) and still serve its page.
//
//go:embed frontend
var frontend embed.FS

const (
	pollIntervalSeconds = 15
	httpPort            = "8080"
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

// routes is the plug-in's HTTP surface. Every URL the page uses is relative:
// it is served at /apps/<appId>/ on local-representative and at
// /host/<id>/apps/<appId>/ through agent-coordinator.
func routes(appID string) http.Handler {
	r := mux.NewRouter()

	r.HandleFunc(representable.UIManifestPath, representable.ServeUIManifest(func() representable.UIManifest { return manifest(appID) }))
	r.HandleFunc(representable.PluginIconPath, representable.ServeSVG(iconSVG))
	r.HandleFunc("/api/ws", handleWebSocket)
	r.HandleFunc("/api/state", handleState)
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

func main() {
	port := flag.String("port", httpPort, "HTTP port to listen on")
	name := flag.String("name", "git-relay", "app id, and the name reported to local-representative: they must match")
	lrHost := flag.String("lr-host", "localhost", "local-representative host/IP")
	lrPort := flag.String("lr-port", "8082", "local-representative representable port; \"\" runs standalone, without a plug-in connection")
	devMode := flag.Bool("dev-mode", false, "dev mode (SDLC sense); must match local-representative's")
	repo := flag.String("repo", os.Getenv("GIT_RELAY_REPO"), "path of the git repository to relay (or $GIT_RELAY_REPO, or the first argument)")
	flag.Parse()

	repoPath := *repo
	if flag.NArg() > 0 {
		repoPath = flag.Arg(0)
	}

	if !representable.ValidAppID(*name) {
		log.Fatalf("--name %q is not a valid app id (see representable.ValidAppID)", *name)
	}

	stateMu.Lock()
	status = Status{Repo: repoPath, Configured: repoPath != "", PollSecs: pollIntervalSeconds}
	stateMu.Unlock()

	go handleBroadcast()

	if *lrPort != "" {
		go connectLoop(lrAddr(*lrHost, *lrPort), *name, *port, *devMode)
	}

	// The monitor runs in the background: a missing or bad repository must
	// not take the plug-in's UI down, since the page is where it is reported.
	go func() {
		if repoPath == "" {
			msg := "no repository configured: pass --repo, a path argument or $GIT_RELAY_REPO"
			log.Print(msg)
			recordSync(fmt.Errorf("%s", msg))
			return
		}
		if err := ManageRepository(repoPath, broadcast); err != nil {
			log.Printf("monitor stopped: %v", err)
			recordSync(err)
		}
	}()

	log.Printf("git-relay %q listening on http://localhost:%s", *name, *port)
	log.Fatal(http.ListenAndServe(":"+*port, routes(*name)))
}
