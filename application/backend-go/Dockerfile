
# ==========================================
# Stage 1 : Build
# ==========================================
FROM cgr.dev/chainguard/go:latest AS builder

WORKDIR /src

# Copy Go dependency definitions
COPY go.mod go.sum ./

# Download Go dependencies
RUN go mod download

# Copy all Go source files
COPY *.go ./

# Run tests
RUN go test ./...

# Compile the application
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/cloud-native-platform .

# ==========================================
# Stage 2 : Runtime
# ==========================================
FROM cgr.dev/chainguard/static:latest

COPY --from=builder /tmp/cloud-native-platform /cloud-native-platform

EXPOSE 8080

ENTRYPOINT ["/cloud-native-platform"]
