# Encurtador

Single-owner URL shortener: one Go binary, an embedded React admin UI, one JSON file.

| Path | What |
|---|---|
| `main.go` | Configuration, the two servers, shutdown |
| `internal/links` | Links in memory, validation, atomic persistence |
| `internal/server` | Public handler, admin API, Cloudflare Access check, public pages |
| `web` | Admin UI; `npm run build` writes the `dist` folder that Go embeds |

- The public handler never gets an admin route. Anything that creates, lists or deletes links stays on the admin port, behind `RequireAccess`.
- Redirects are temporary and uncached, because links expire and can be deleted.
- UI text is Portuguese and lives in the components, `messages.json` and the page templates; code and docs are English.
- Commands and release steps are in the [README](README.md#develop). CI runs `npm run lint`, `npm run build`, `go test -race`, golangci-lint and govulncheck.
