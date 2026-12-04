module github.com/je-sidestuff/git-relay

go 1.25

require (
	github.com/gorilla/mux v1.8.1
	github.com/gorilla/websocket v1.5.3
	representable v0.0.0
)

// representable is vendored under third_party/, as the other external UFA
// plug-ins do (a copy of AI-evo1-spiral's representable/ module).
replace representable => ./third_party/representable
