.PHONY: all build run test clean

BINARY_NAME=git-relay

all: build

build:
	go build -o $(BINARY_NAME) .

# Runs the app in the foreground. It reads GIT_RELAY_REPO (the repository to
# relay) and GIT_RELAY_PORT (default 8080) from the environment; a UFA
# local-representative sets them from git-relay-ufa-management.
run: build
	./$(BINARY_NAME) $(ARGS)

test:
	go vet ./... && go test ./...

clean:
	go clean; rm -f $(BINARY_NAME)
