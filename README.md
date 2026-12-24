# Currency Converter API

A RESTful API for daily exchange rates and currency conversion, built on [Laravel for Go](https://laravel.com/go).

It fetches the European Central Bank's daily reference rates, caches them in Redis, and converts between any pair of the ~30 currencies the ECB publishes using exact decimal arithmetic.

This is a port of [currency-laravel-rust](https://github.com/myxiaoao/currency-laravel-rust) (Laravel for Rust) to Laravel for Go.

## Features

- Daily reference rates from the ECB, refreshed hourly by the Laravel scheduler
- Conversion between any two currencies through a direct cross rate, with no full rebase per request
- Rates quoted against any base currency
- Exact decimals (`numeric.Decimal`, with exact rational arithmetic for cross rates), never floating point
- Derived rates quoted to 6 significant figures and amounts rounded to the currency's ISO 4217 minor unit, with configurable half-up or half-even rounding
- Redis-backed cache through Laravel's cache API, with an in-memory store for tests
- Per-client rate limiting and HTTP caching (`Cache-Control`, `ETag`) for `/api/*`
- CORS for `/api/*`, structured JSON errors, and graceful shutdown from the framework

## Requirements

- Go 1.27 or later
- Redis 7 or later (or Valkey)
- Optional: the [Laravel CLI](https://laravel.com/go/docs/installation#installing-the-laravel-cli) for `laravel dev` and `laravel <command>`

## Getting started

### Docker Compose

```bash
docker compose up -d
```

This starts Redis, the API on `http://localhost:8000`, and a scheduler that refreshes the rates every hour. The API loads today's rates when it starts.

The `app` service has a healthcheck on `/up`, and `docker compose ps` reports it as `healthy` once the API is serving. The `Dockerfile` downloads Go modules in their own layer, so they're only fetched again when `go.mod` or `go.sum` change.

The framework waits up to `SERVER_SHUTDOWN_TIMEOUT` (default 20s) for in-flight work on shutdown, but Docker sends SIGKILL after 10s by default. Compose therefore sets `stop_grace_period: 25s` on `app` and `scheduler`; keep it a little above the shutdown timeout if you change either.

### Running locally

```bash
cp .env.example .env
go run . rates:update     # Fetches today's rates from the ECB
go run .                  # Serves the API on http://127.0.0.1:8000
```

With the Laravel CLI installed, `laravel rates:update` runs the command, and `laravel dev` starts the server through [Air](https://github.com/air-verse/air) (`go install github.com/air-verse/air@latest`), rebuilding and restarting it when you save a `.go` file, `go.mod`, `go.sum` or `.env`. `laravel dev` just runs `npm run dev`, so the minimal `package.json` in this repository exists only to point that script at Air; the project has no frontend or queue.

Run the scheduler in a second terminal so the rates stay current:

```bash
go run . schedule:work
```

## API

### `GET /api/latest`

The latest rates, quoted against EUR unless you pass `base`.

| Parameter | Description |
| --- | --- |
| `base` | Optional. A currency code to quote the rates against, such as `USD`. |

```bash
curl "http://localhost:8000/api/latest?base=USD"
```

```json
{
  "date": "2024-12-04",
  "base": "USD",
  "rates": {
    "EUR": "0.952381",
    "GBP": "0.809524",
    "JPY": "150.667"
  }
}
```

### `GET /api/convert`

Converts an amount from one currency to another.

| Parameter | Description |
| --- | --- |
| `from` | Required. The 3-letter code of the source currency. |
| `to` | Required. The 3-letter code of the target currency. |
| `amount` | Required. A non-negative decimal, such as `100.50`. |

```bash
curl "http://localhost:8000/api/convert?from=USD&to=EUR&amount=100.50"
```

```json
{
  "from": "USD",
  "to": "EUR",
  "amount": "100.50",
  "result": "95.71",
  "rate": "0.952381",
  "date": "2024-12-04"
}
```

Currency codes are case-insensitive. Every number is a decimal string, so no precision is lost in JSON.

### `GET /api/currencies`

The currencies you can quote and convert: EUR plus every currency in the latest ECB rates, sorted.

```bash
curl "http://localhost:8000/api/currencies"
```

```json
{
  "date": "2024-12-04",
  "base": "EUR",
  "currencies": ["EUR", "GBP", "JPY", "USD"]
}
```

### Precision and rounding

- **Published rates** in `/api/latest` without `base` are returned exactly as the ECB publishes them.
- **Derived rates** (cross rates and rebased rates) are rounded to 6 significant figures, the convention EC 1103/97 uses for euro conversion rates. A fixed number of decimal places would erase tiny rates such as IDR → EUR (`0.000050115`).
- **`result`** is computed from the unrounded cross rate, then rounded to the target currency's ISO 4217 minor unit: 0 decimals for ISK, JPY, and KRW, 2 for every other currency the ECB quotes. It may therefore differ slightly from `amount × rate`.
- **Halves** round up (half-up, the commercial convention) by default. Set `CURRENCY_ROUNDING=half_even` for banker's rounding.

The ECB publishes its reference rates for information only; they aren't transaction rates.

### `GET /health`

Whether the rate cache is reachable, the date of the stored rates, and whether they are stale.

```json
{ "status": "ok", "cache": "healthy", "last_update": "2024-12-04", "stale": false }
```

- `status` is always `ok` while the application is serving requests.
- `cache` is `unhealthy` when the cache can't be read within 2 seconds, and `last_update` is then `null`. The check still answers `200`.
- `stale` is `true` once more than `RATES_STALE_AFTER_DAYS` weekdays (3 by default) have passed since `last_update`. The ECB publishes on weekdays only, so weekends never count; the default also absorbs the Easter holidays and the hours before each day's update. `stale` is also `true` whenever `last_update` is `null`, because no rates have been stored or the cache can't be read.

Alert on `stale` or `cache` rather than `status`.

### `GET /up`

Laravel's [health route](https://laravel.com/go/docs/routing#the-health-route). It responds with `200` once the application has booted, so point load balancers here.

### `GET /`

The service's name, version, and endpoints.

### Rate limiting

Each client may send `API_RATE_LIMIT` requests a minute (60 by default) to `/api/*`. `/`, `/health`, and `/up` aren't limited. Every `/api` response carries `X-RateLimit-Limit` and `X-RateLimit-Remaining`. A client over the limit gets a `429` with a `Retry-After` header saying how many seconds to wait. The limit is a token bucket, so a client may burst through its allowance and then regains one request every `60 / API_RATE_LIMIT` seconds.

Clients are told apart by IP address, except that all the addresses in an IPv6 `/64` network share one allowance. The counters live in the cache, so every instance sharing the same Redis (and `CACHE_PREFIX`) shares each client's allowance.

Behind a load balancer or reverse proxy, every request arrives from the proxy's address, so all clients would share one allowance. Set `TRUSTED_PROXIES` to the proxy's addresses or networks, such as `10.0.0.0/8`, and the client's address is read from `X-Forwarded-For` instead. `*` trusts whichever proxy calls the API; with a CDN in front of the load balancer, list every proxy's network instead. Without `TRUSTED_PROXIES`, `X-Forwarded-*` headers are ignored, because any client could forge them, even on Laravel Cloud. So set `TRUSTED_PROXIES` whenever the API runs behind Laravel Cloud or another load balancer; on Laravel Cloud, `*` is enough as long as the API can only be reached through the platform's entry point.

### Caching

Successful responses from `/api/latest`, `/api/convert`, and `/api/currencies` carry `Cache-Control: public, max-age=600` and an `ETag`, so browsers and CDNs may reuse them for 10 minutes. The rates are polled hourly and change once a day, so this delays new rates by at most 10 minutes. A request whose `If-None-Match` lists the current `ETag` gets a `304 Not Modified` without a body. Errors are never marked as cacheable.

### Errors

Errors are JSON with a `message`:

| Status | When |
| --- | --- |
| `400` | A query parameter is missing or invalid. The response lists each field under `errors`. |
| `404` | A currency isn't in the ECB's rates. |
| `429` | The client has sent too many requests. See [rate limiting](#rate-limiting). |
| `503` | No rates have been fetched yet, or the cache (Redis) can't be reached. A cache outage also carries `Retry-After: 60`, and the rate limiter answers the same way because its counters live in the cache. |

```json
{
  "message": "The from field format is invalid. (and 1 more error)",
  "errors": {
    "from": ["The from field format is invalid."],
    "amount": ["The amount field is required."]
  }
}
```

## Configuration

Settings come from environment variables or `.env`. See `.env.example`.

| Variable | Description | Default |
| --- | --- | --- |
| `APP_ENV` | `local`, `production`, and so on | `production` |
| `APP_DEBUG` | Show error details. Keep it `false` in production. | `false` |
| `APP_NAME` | The service name shown at `/`, also used to build the cache prefix | `Laravel` |
| `APP_URL` | The public URL. In production, Laravel only answers requests for this host and its subdomains; on Laravel Cloud, also for the environment's other domains. | |
| `SERVER_HOST` / `SERVER_PORT` | The address to listen on | `127.0.0.1` / `8000` |
| `REDIS_URL` | The Redis server | `redis://127.0.0.1:6379` |
| `REDIS_CACHE_DB` | The Redis database for the cache | `1` |
| `CACHE_STORE` | `redis`, or `memory` for a single process | `memory` |
| `API_RATE_LIMIT` | How many requests a minute each client may send to `/api/*`. At least `1`. | `60` |
| `TRUSTED_PROXIES` | Comma-separated IP addresses or networks of the proxies in front of the API, or `*`. The API refuses to start if an entry isn't an address or network. | None |
| `ECB_URL` | The ECB daily feed | ECB's `eurofxref-daily.xml` |
| `CURRENCY_ROUNDING` | How derived rates and amounts round halves: `half_up` or `half_even` | `half_up` |
| `RATES_STALE_AFTER_DAYS` | How many weekdays may pass after the rates' date before `/health` reports them as `stale` | `3` |
| `LOG_LEVEL` | The log level | `info` |

## How it works

1. `rates:update` (`commands/update_rates.go`) downloads the ECB's XML feed, parses it (`ecb/ecb.go`), and stores the rates in the cache for 30 days, so they outlive weekends and holidays.
2. The schedule in `commands/schedule.go` runs `rates:update` every hour, so the new rates are picked up soon after the ECB publishes (the feed is fetched with retries).
3. The handlers in `handlers/` read the cached rates and convert or rebase them with `currency.Rates` (`currency/currency.go`).

The ECB quotes every rate against EUR. To convert USD to JPY, the API divides the two EUR rates: `result = amount × (EUR → JPY) / (EUR → USD)`, rounded to whole yen.

## Project layout

```
bootstrap/app.go              # Routes, rate limiting, trusted proxies, commands, and services
commands/                     # The rates:update command and the schedule
ecb/                          # ECB feed client and parser
handlers/                     # rates, conversions, currencies, health, home
routes/
├── api.go                    # /api/latest, /api/convert, /api/currencies, cache headers
└── status.go                 # /, /health
services/services.go          # The ECB feed and rate settings, read from the environment
currency/                     # Rates, conversion, rebasing, rounding, and their cache storage
tests/feature/                # Feature and command tests
```

## Development

```bash
go test ./...                       # Unit and feature tests, no Redis or network needed
go vet ./...
gofmt -w .
go run . route:list                 # List the routes
go run . schedule:list              # List scheduled tasks
```

## Deployment

Build a binary with `go build -o app .`, or use the `Dockerfile`. Keep `public/` and `storage/` next to the binary. In production:

- Set `APP_ENV=production`, `APP_DEBUG=false`, `APP_URL`, `REDIS_URL`, and `CACHE_STORE=redis`.
- Listen on all interfaces with `SERVER_HOST=0.0.0.0` when running in a container.
- Behind a load balancer, set `TRUSTED_PROXIES` so each client gets its own [rate limit](#rate-limiting).
- Run `rates:update` once on deploy, and run the scheduler with a cron entry (`* * * * * cd /path/to/app && ./app schedule:run`) or a `schedule:work` process.
- If Redis may become unreachable rather than refuse connections, consider a shorter connect timeout, such as `REDIS_URL=redis://host:6379?dial_timeout=1s`; otherwise `/api` requests wait out the Redis client's 5 second default before answering `503`.
- Responses aren't compressed by the API, so let your reverse proxy or CDN compress them if you need it.

See Laravel's [deployment guide](https://laravel.com/go/docs/deployment) for more.

## License

MIT. See [LICENSE](LICENSE).
