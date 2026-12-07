# Build stage
# The tag must match the `go` line of go.mod. Official golang images set
# GOTOOLCHAIN=local, so a tag older than go.mod refuses to build instead of
# downloading the newer toolchain the way CI does.
FROM golang:1.27-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies (alpine already has ca-certificates in golang image)
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o /mailsorter ./cmd/server

# Final stage
# alpine:3 (major tag) rather than alpine:latest: the runtime image should not
# silently move under a deployment because a new minor was published.
FROM alpine:3

# The server never needs root: no port below 1024, no writes outside its
# working directory. Running as an unprivileged user means a handler-level
# compromise does not start as root inside the container.
RUN addgroup -S mailsorter && adduser -S -G mailsorter mailsorter

WORKDIR /app

# Copy ca-certificates from builder
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy the binary from builder
COPY --from=builder /mailsorter .

RUN chown -R mailsorter:mailsorter /app
USER mailsorter

EXPOSE 8080

CMD ["./mailsorter"]
