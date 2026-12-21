<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Encurtador</h1>

<p align="center">
  <a href="https://github.com/jhermesn/encurtador/actions/workflows/ci.yml"><img alt="ci" src="https://github.com/jhermesn/encurtador/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

A self-hosted URL shortener for one owner. Anyone can open a link; only you can create one. It is a single Go binary with the admin UI inside, and it stores the links in one JSON file: no database, no cache server.

![Admin page: a form with destination, link ending, expiry and password, and the list of links with copy and delete buttons](docs/admin.webp)

## Features

- Custom or random endings, optional expiry, optional password.
- Two ports: the public one opens links and has no admin route; the admin one creates, lists and deletes them.
- The admin port accepts only requests with a valid [Cloudflare Access](https://developers.cloudflare.com/cloudflare-one/identity/authorization-cookie/validating-json/) token.
- Password attempts are limited to 10 per minute and opened links to 120 per minute, per visitor.
- The file is replaced atomically, so a copy of it at any moment is a valid backup.

## Run

```sh
docker run -p 8080:8080 -p 8081:8081 -v encurtador:/data \
  -e BASE_URL=https://go.example.com \
  -e ACCESS_TEAM_DOMAIN=<team>.cloudflareaccess.com \
  -e ACCESS_AUD=<application audience tag> \
  ghcr.io/jhermesn/encurtador:1.0.0
```

Publish port 8080 on the short domain and port 8081 on another hostname, protected by a Cloudflare Access application. The container runs as UID 65532, which needs write access to `/data`. Run one replica: the links live in its memory.

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | required | Address of the short links |
| `ACCESS_TEAM_DOMAIN` | required | Cloudflare Zero Trust team domain |
| `ACCESS_AUD` | required | Audience tag of the Access application that protects the admin hostname |
| `PORT` | `8080` | Public port, with `GET /healthz` |
| `ADMIN_PORT` | `8081` | Admin port |
| `DATA_FILE` | `/data/links.json` | Where the links are saved |
| `CLIENT_IP_HEADER` | empty | Header the reverse proxy sets with the visitor's address (`CF-Connecting-IP` behind Cloudflare). Leave empty without a proxy, because visitors could forge it |
| `INSECURE_NO_AUTH` | empty | `true` turns the admin login off, for local development |

## Develop

Go 1.27 and Node 26.

```sh
cd web && npm ci && npm run build && cd ..   # the Go build embeds web/dist
go test ./...
BASE_URL=http://localhost:8080 DATA_FILE=links.json INSECURE_NO_AUTH=true go run .
cd web && npm run dev                        # UI with hot reload, proxying /api to port 8081
```

Releases: push a `vX.Y.Z` tag and the workflow publishes the image for amd64 and arm64 with an SBOM and signed provenance. Check it with `gh attestation verify oci://ghcr.io/jhermesn/encurtador:<version> -R jhermesn/encurtador`.

## License

[MIT](LICENSE). UI icons from [Lucide](https://lucide.dev) (ISC).
