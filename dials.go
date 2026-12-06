package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Two dials set how often git-relay works, in seconds:
//   - push: how often local changes are committed and pushed;
//   - pull: how often the remote is fetched and pulled.
//
// Precedence at start: the page's saved value, else --push-seconds /
// --pull-seconds, else $GIT_RELAY_PUSH_SECONDS / $GIT_RELAY_PULL_SECONDS,
// else the default. The page changes them at runtime, taking effect on the
// running monitor within a second.

const (
	defaultPushSecs = 15
	defaultPullSecs = 15
	minDialSecs     = 1
	maxDialSecs     = 86400
)

var (
	dialsMu  sync.Mutex
	pushSecs = defaultPushSecs
	pullSecs = defaultPullSecs
)

func validDial(n int) error {
	if n < minDialSecs || n > maxDialSecs {
		return fmt.Errorf("interval must be between %d and %d seconds", minDialSecs, maxDialSecs)
	}
	return nil
}

func getDials() (push, pull int) {
	dialsMu.Lock()
	defer dialsMu.Unlock()
	return pushSecs, pullSecs
}

// setDials validates and applies both dials and mirrors them into the status.
func setDials(push, pull int) error {
	if err := validDial(push); err != nil {
		return fmt.Errorf("push: %w", err)
	}
	if err := validDial(pull); err != nil {
		return fmt.Errorf("pull: %w", err)
	}
	dialsMu.Lock()
	pushSecs, pullSecs = push, pull
	dialsMu.Unlock()

	stateMu.Lock()
	status.PushSecs, status.PullSecs = push, pull
	stateMu.Unlock()
	return nil
}

// envDial reads a valid interval from the environment, or def.
func envDial(key string, def int) int {
	if v := strings.TrimSpace(envOr(key, "")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && validDial(n) == nil {
			return n
		}
	}
	return def
}

// due reports whether a job last run at last, repeating every secs seconds,
// should run at now. A job that has never run is always due.
func due(last time.Time, secs int, now time.Time) bool {
	return last.IsZero() || now.Sub(last) >= time.Duration(secs)*time.Second
}

// handleDials takes the dials from the page: a form post (redirected back) or
// JSON {"push_seconds": n, "pull_seconds": n}.
func handleDials(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	var push, pull int
	var perr error
	isJSON := strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	if isJSON {
		var body struct {
			Push int `json:"push_seconds"`
			Pull int `json:"pull_seconds"`
		}
		perr = json.NewDecoder(r.Body).Decode(&body)
		push, pull = body.Push, body.Pull
	} else {
		if push, perr = strconv.Atoi(strings.TrimSpace(r.FormValue("push_seconds"))); perr == nil {
			pull, perr = strconv.Atoi(strings.TrimSpace(r.FormValue("pull_seconds")))
		}
	}
	var err error
	if perr != nil {
		err = fmt.Errorf("intervals must be whole numbers of seconds")
	} else {
		err = setDials(push, pull)
	}
	if err == nil {
		if serr := saveDials(push, pull); serr != nil {
			log.Printf("could not remember intervals: %v", serr)
		}
	} else {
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
	http.Redirect(w, r, "../", http.StatusSeeOther)
}
