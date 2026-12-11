# Laravel for Go Application

This is an API-only Laravel for Go application (no database, no frontend). It serves ECB exchange rates and currency conversions, caching the rates through Laravel's cache API (Redis in production, memory in tests).

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`): routes, the proxy and rate limit middleware, commands, schedule, and services.
- `routes/` — Route definitions (`api.go` under `/api`, `status.go` for the bare routes `/` and `/health`).
- `handlers/` — Request handler packages organized by resource.
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`: the ECB feed and the rate settings.
- `commands/` — Console commands (`rates:update`) and the schedule in `schedule.go`.
- `ecb/` — The European Central Bank feed client and parser.
- `support/currency/` — Exchange rates, conversion, rebasing, rounding, and their cache storage.
- `tests/feature/` — Feature and command tests using `tests.New(t)`; plain unit tests live beside the code they test.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Convert`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel rates:update`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`httpclienttest.New`, etc.), and test commands and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, faking subsystems, and testing commands and scheduled code directly.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
