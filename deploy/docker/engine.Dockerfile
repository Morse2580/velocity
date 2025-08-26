# Multi-stage Dockerfile for payment engine
# Optimized for security, performance, and minimal attack surface

# Build stage
FROM golang:1.22-alpine AS builder

# Build arguments
ARG BUILD_VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Create app directory
WORKDIR /build

# Copy go mod files for dependency caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application with optimization flags
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X main.version=${BUILD_VERSION} -X main.buildTime=${BUILD_TIME} -X main.gitCommit=${GIT_COMMIT}" \
    -trimpath \
    -o payment-engine \
    ./cmd/engine

# Verify binary
RUN ./payment-engine --version

# Final stage - minimal runtime image
FROM scratch

# Import timezone data and certificates from builder
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Create non-root user structure (scratch doesn't have /etc/passwd)
COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/group /etc/group

# Create app user and directories in builder, then copy
FROM builder AS final-prep
RUN addgroup -g 10001 -S appgroup && \
    adduser -u 10001 -S -D -G appgroup -H -s /sbin/nologin appuser && \
    mkdir -p /app/data /app/logs /app/tmp && \
    chown -R appuser:appgroup /app

# Final minimal image
FROM scratch AS final

# Copy user and group files
COPY --from=final-prep /etc/passwd /etc/passwd
COPY --from=final-prep /etc/group /etc/group

# Copy certificates and timezone data
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Copy application directories with proper ownership
COPY --from=final-prep --chown=10001:10001 /app /app

# Copy the binary
COPY --from=builder --chown=10001:10001 /build/payment-engine /app/payment-engine

# Set user
USER 10001:10001

# Set working directory
WORKDIR /app

# Expose ports
EXPOSE 8080 9090

# Health check
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/app/payment-engine", "--health-check"]

# Set environment variables for production optimization
ENV GOGC=100
ENV GOMEMLIMIT=1800MiB
ENV GOMAXPROCS=2

# Labels for container metadata
LABEL org.opencontainers.image.title="Payment Engine" \
      org.opencontainers.image.description="Real-time payments decision engine with ≤30ms p99 latency" \
      org.opencontainers.image.version="${BUILD_VERSION}" \
      org.opencontainers.image.created="${BUILD_TIME}" \
      org.opencontainers.image.revision="${GIT_COMMIT}" \
      org.opencontainers.image.vendor="Instant Engine" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.source="https://github.com/instant-engine/payment-engine" \
      security.payment-engine.io/level="high" \
      performance.payment-engine.io/slo="p99-30ms"

# Command
ENTRYPOINT ["/app/payment-engine"]
CMD ["--config=/app/config/config.yaml"]