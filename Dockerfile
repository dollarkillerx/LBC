# Multi-stage build for LBC (Load Balancer Controller)

# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /build


# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -o lbc cmd/lbc/main.go

# Runtime stage
FROM alpine:latest

# Run as root as requested
USER root


WORKDIR /root/

# Copy binary from builder
COPY --from=builder /build/lbc .

# Run the binary
CMD ["./lbc"]