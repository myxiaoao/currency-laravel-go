# Download modules in their own layer so source-only changes skip refetching them...
FROM golang:1.27-bookworm AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app .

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
