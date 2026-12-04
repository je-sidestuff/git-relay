# Backend build stage
FROM golang:1.25-alpine AS backend-builder

# Install git (required for the application to work)
RUN apk add --no-cache git

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy the gitrelay source
COPY . .

# Build the gitrelay binary
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o gitrelay .

# Final stage
FROM alpine:latest

# Install git (required for the application to work)
RUN apk add --no-cache git openssh-client

WORKDIR /app

# Copy the binary from backend builder
COPY --from=backend-builder /build/gitrelay .

# Create a directory for the repository to be mounted
RUN mkdir -p /repo

# Trust that the mounted repo is safe
RUN git config --global --add safe.directory /repo
RUN git config --global user.email "gitrelay@localhost" && \
    git config --global user.name "Git Relay"

# Expose the HTTP port
EXPOSE 8080

# Set up SSH directory and permissions to allow for SSH authentication
RUN mkdir -p /root/.ssh && chmod 700 /root/.ssh

# Set the entrypoint
ENTRYPOINT ["/app/gitrelay"]

# Default command (can be overridden). The frontend is embedded in the binary.
# In a container there is usually no local-representative beside it, so run
# standalone; pass "--lr-host <host> --lr-port 8082" to register as a plug-in.
CMD ["--lr-port", "", "/repo"]
