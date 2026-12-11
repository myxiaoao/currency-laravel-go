# syntax=docker/dockerfile:1
# Go module and build caches are BuildKit cache mounts: they speed up rebuilds but never land in image layers...
FROM golang:1.27-bookworm AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
	go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app .

# Runtime stage
FROM debian:bookworm-slim

WORKDIR /app

RUN apt-get update && \
	apt-get install -y --no-install-recommends ca-certificates && \
	rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/app ./
COPY public ./public
COPY storage ./storage

ENV APP_ENV=production \
	APP_DEBUG=false \
	SERVER_HOST=0.0.0.0 \
	SERVER_PORT=8000 \
	CACHE_STORE=redis

EXPOSE 8000

# Load today's rates before serving, but serve anyway if the ECB is unreachable...
CMD ["sh", "-c", "./app rates:update || true; exec ./app"]
