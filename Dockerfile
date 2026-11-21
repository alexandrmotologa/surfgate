# Build stage
FROM golang:1.27-alpine AS builder

WORKDIR /app

# Install git and ca-certificates
RUN apk add --no-cache git ca-certificates

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X main.version=1.0.0 -X main.commit=docker" \
    -o /app/surfgate ./cmd/surfgate

# Runtime stage
FROM alpine:3.20

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app
COPY --from=builder /app/surfgate /usr/local/bin/surfgate
COPY surfgate.yaml /app/surfgate.yaml

EXPOSE 8600 8686

ENTRYPOINT ["surfgate"]
CMD ["proxy", "--listen", ":8600", "--cockpit-port", ":8686"]
