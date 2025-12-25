# Build Stage
FROM golang:alpine AS builder

WORKDIR /app

# Install git for fetching dependencies
RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -o gocompress .

# Runtime Stage
FROM alpine:latest

WORKDIR /app

# Install runtime dependencies: FFmpeg and CA Certificates
RUN apk add --no-cache ffmpeg ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /app/gocompress .

# Create output and temp directories just in case, though app creates them
RUN mkdir output temp

EXPOSE 3000

ENTRYPOINT ["./gocompress"]
