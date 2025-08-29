# Multi-stage build for MCPDB
FROM golang:1.21-alpine AS builder

# Set working directory
WORKDIR /app

# Install build dependencies
RUN apk add --no-cache gcc musl-dev sqlite-dev

# Copy source code
COPY . .

# Build the application
RUN go mod tidy && \
    CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o mcpdb-server ./cmd/server && \
    CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o mcpdb-tool ./cmd/tool

# Create a unified binary that can run both server and tool commands
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o mcpdb ./cmd/tool

# Runtime stage
FROM alpine:latest

# Install runtime dependencies
RUN apk --no-cache add ca-certificates sqlite tzdata

# Create non-root user
RUN adduser -D -s /bin/sh mcpdb

# Create directories
RUN mkdir -p /app /data /etc/mcpdb && chown -R mcpdb:mcpdb /app /data /etc/mcpdb

WORKDIR /app

# Copy binaries from builder
COPY --from=builder /app/mcpdb-server /usr/local/bin/
COPY --from=builder /app/mcpdb-tool /usr/local/bin/
COPY --from=builder /app/mcpdb /usr/local/bin/

# Copy configuration
COPY --from=builder /app/config.yaml /etc/mcpdb/

# Set proper permissions
RUN chmod +x /usr/local/bin/mcpdb* && chown mcpdb:mcpdb /usr/local/bin/mcpdb*

# Switch to non-root user
USER mcpdb

# Expose ports
EXPOSE 8080 9090

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# Default command runs the server
CMD ["/usr/local/bin/mcpdb-server"]