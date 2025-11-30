# ---------- Build stage ----------
FROM golang:1.23 AS builder

WORKDIR /app

# Copy and download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy code and build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o internal-transfers ./cmd/server

# ---------- Runtime stage ----------
FROM alpine:latest

WORKDIR /app

# Install pg_isready tool
RUN apk add --no-cache postgresql-client

# Copy binary from build stage
COPY --from=builder /app/internal-transfers .

EXPOSE 8080

# Default command (the compose file overrides this with the wait logic)
CMD ["./internal-transfers"]
    