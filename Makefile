.PHONY: all build run test clean deploy-dev-binaries

BINARY_NAME=git-relay

# Hooks for local-representative's plug-in dev repo flow (docs/DevMode.md in
# AI-evo1-spiral): LR passes DEV_PLUGIN_BIN on the command line and deploys
# whatever is built there itself.
DEV_PLUGIN_BIN ?= $(BINARY_NAME)

all: build

build:
	go build -o $(BINARY_NAME) .

run: build
	./$(BINARY_NAME) $(ARGS)

test:
	go vet ./... && go test ./...

clean:
	go clean; rm -f $(BINARY_NAME)

# Builds the plug-in to $(DEV_PLUGIN_BIN) and nothing more: it doesn't
# install or launch anything (LR does both).
deploy-dev-binaries:
	go build -o $(DEV_PLUGIN_BIN) .
