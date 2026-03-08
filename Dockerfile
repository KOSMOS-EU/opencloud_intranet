# Build stage
FROM docker.io/golang:1.22-alpine AS builder

WORKDIR /build

# Install dependencies
RUN apk add --no-cache git

# Copy go mod files
COPY go.mod go.sum* ./
RUN go mod download

# Copy source
COPY . .

# Build
ARG VERSION=dev
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-X main.BuildVersion=${VERSION} -X main.BuildTime=${BUILD_TIME}" \
    -o portal ./cmd/portal

# Runtime stage
FROM docker.io/alpine:3.19

WORKDIR /app

# Install ca-certificates for HTTPS
RUN apk add --no-cache ca-certificates

# Copy binary
COPY --from=builder /build/portal /app/portal

# Copy static assets, templates, and site-specific files
COPY static/ /app/static/
COPY templates/ /app/templates/
COPY sites/ /app/sites/
COPY sites.yaml /app/sites.yaml

# Create non-root user
RUN adduser -D -u 1000 portal
USER portal

EXPOSE 8080 9180

ENTRYPOINT ["/app/portal"]
CMD ["server"]
