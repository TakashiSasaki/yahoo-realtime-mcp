# yahoo-realtime-mcp

A Go-based Model Context Protocol (MCP) server for **Yahoo! Realtime Search** (`https://search.yahoo.co.jp/realtime/api/v1/pagination`), supporting both **stdio** and **Streamable HTTP** transports.

## Purpose

This server is intended as a **complementary fallback** for searching X (Twitter) posts when primary X search tools (such as `x-scraper`) return no results, miss recent posts, or are unavailable.

## Scope & Important Limitations

> [!IMPORTANT]
> These constraints are also embedded into the MCP tool description so LLM clients know when to use—and when not to use—this tool.

- **Very recent posts only**: Yahoo! Realtime Search only indexes recent posts; it is **not** a historical archive.
- **Primarily Japanese-language posts**: Coverage is focused on Japanese posts / Japan-centric topics. Non-Japanese queries are generally out of scope and unlikely to return useful results.
- **Unofficial internal endpoint**: Relies on Yahoo! Japan's internal `GET https://search.yahoo.co.jp/realtime/api/v1/pagination` JSON endpoint without an official API SLA or stability guarantee.

## MCP Tool Specification

### `search_realtime_posts`

**Tool description (exposed to LLM clients in English):**
> Search recent X (Twitter) posts via Yahoo! Realtime Search as a complementary fallback when primary X search tools return no or insufficient results. IMPORTANT: This service only indexes very recent, primarily Japanese-language posts; historical archives and non-Japanese queries are generally out of scope. Uses an unofficial Yahoo! Japan endpoint.

#### Parameters

| Parameter | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `p` | `string` | Yes | Search query string. Supports Yahoo! Realtime Search operators (e.g., `OR`, `-exclude`, `ID:username`, `@username`, `#hashtag`, `URL:domain`). |
| `md` | `string` | No | Sort order: `"t"` for chronological/latest (default) or `"h"` for hot/trending. |
| `results` | `integer` | No | Maximum number of posts to return (`1`–`40`, default `20`). |
| `mtype` | `string` | No | Filter by media type: `"image"` or `"video"`. |
| `start` | `integer` | No | 1-based pagination offset. |
| `oldest_tweet_id` | `string` | No | Cursor post ID (`oldestTweetId`) for fetching older pages. |
| `since` | `integer` | No | Unix timestamp (seconds) lower bound. |
| `until` | `integer` | No | Unix timestamp (seconds) upper bound. |

#### Search Operators in `p`

- Multiple keywords (AND): `愛媛大学 AI`
- OR search: `愛媛大学 OR 松山大学`
- Exclude keyword: `愛媛大学 -入試`
- Specific account: `ID:username`
- Mentions to account: `@username`
- Hashtag: `#愛媛大学`
- Domain in URL: `URL:example.com`

*(Note: Parameters such as `rkf`, `b`, `span`, `interval`, `lang`, and `safe` are known to have no filtering effect on this endpoint and are not exposed.)*

### `get_realtime_post_detail`

**Tool description (exposed to LLM clients in English):**
> Fetch a specific X (Twitter) post and its recent replies via Yahoo! Realtime Search as a complementary fallback when primary X tools fail. IMPORTANT: This service only indexes very recent, primarily Japanese-language posts; older posts or non-Japanese threads are generally unavailable. Uses an unofficial Yahoo! Japan endpoint.

#### Parameters

| Parameter | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `tweet_id` | `string` | Yes | Numeric X post ID (e.g., from `search_realtime_posts`'s `id` field). |
| `results` | `integer` | No | Maximum number of replies to return (`1`–`40`, default `20`). |
| `start` | `integer` | No | 1-based reply offset for pagination. |
| `oldest_tweet_id` | `string` | No | Cursor reply ID (`oldestTweetId`) for fetching older replies. |

## Build & Usage

```bash
go build -o bin/yahoo-realtime-mcp ./cmd/yahoo-realtime-mcp
```

### Version Check

```bash
./bin/yahoo-realtime-mcp -version
```

### `stdio` Transport (default)

```bash
./bin/yahoo-realtime-mcp
```

### Streamable HTTP Transport

```bash
./bin/yahoo-realtime-mcp -http 127.0.0.1:8799
```

Endpoints exposed in HTTP mode:
- `POST /mcp` / `GET /mcp` / `DELETE /mcp` — MCP Streamable HTTP endpoint
- `GET /healthz` — Health check (`200 OK`)

Environment variables:
- `YAHOO_REALTIME_MCP_HTTP`: Listen address (e.g., `127.0.0.1:8799`); overridden by `-http`.
- `YAHOO_REALTIME_USER_AGENT`: Optional custom `User-Agent` header for upstream requests.

## Deployment (`systemd --user`)

Per host policy, source code is tracked in `/data/yahoo-realtime-mcp/main/`, while production binaries and service definitions reside on `/`:

- Binary: `~/.local/opt/yahoo-realtime-mcp/releases/<short-sha>/yahoo-realtime-mcp` (with `current` symlink and `~/.local/bin/yahoo-realtime-mcp`)
- Unit file: `~/.config/systemd/user/yahoo-realtime-mcp.service` (template in `deploy/yahoo-realtime-mcp.service`)

```bash
systemctl --user daemon-reload
systemctl --user enable --now yahoo-realtime-mcp.service
systemctl --user status yahoo-realtime-mcp.service
```

### Reverse Proxy (Caddy)

To expose the Streamable HTTP endpoint over HTTPS, add a Caddy site block based on [`deploy/yahoo-realtime.caddy.example`](deploy/yahoo-realtime.caddy.example):

1. Point your subdomain's DNS (`CNAME` or `A`/`AAAA`) to the host and wait for propagation before reloading Caddy so TLS certificate issuance succeeds.
2. Copy `deploy/yahoo-realtime.caddy.example` into your Caddy config directory, replace `<your-domain>` and `<trusted-ip-or-cidr>`, and `import` it from your `Caddyfile`.
3. Key directives included in the example:
   - `HEAD /mcp*` returning `200` with `Content-Type: application/json` for MCP client preflight probes.
   - `/.well-known/oauth-protected-resource*` returning `404` when no OAuth flow is configured.
   - `reverse_proxy 127.0.0.1:8799` with `flush_interval -1` for Streamable HTTP / SSE streaming.
4. Validate and reload Caddy:

```bash
caddy validate --config /path/to/Caddyfile
systemctl --user reload caddy.service
curl -sS https://<your-domain>/healthz
```

### OpenAI Secure MCP Tunnel (`tunnel-client` for ChatGPT)

To connect ChatGPT via an OpenAI Secure MCP Tunnel:

1. Create a profile config (e.g., `~/.config/tunnel-client/yahoo-realtime.yaml` with `chmod 600`) based on [`deploy/tunnel-client.yaml.example`](deploy/tunnel-client.yaml.example), setting your `tunnel_id`, `api_key` file reference, and `mcp.server_urls` (`http://127.0.0.1:8799/mcp`).
2. Start and supervise the tunnel via `systemd --user` (do **not** run `tunnel-client runtimes connect` for a systemd-managed profile, as that spawns a duplicate poller for the same `tunnel_id`):

```bash
systemctl --user enable --now tunnel-client@yahoo-realtime.service
systemctl --user status tunnel-client@yahoo-realtime.service --no-pager
```

3. Verify a single poller process and readiness:

```bash
pgrep -af 'tunnel-client run .*--profile yahoo-realtime'
curl -s "$(cat ~/.local/state/tunnel-client/health/yahoo-realtime.url)/readyz"
```

### ChatGPT MCP Connector Description Example

When registering the endpoint in ChatGPT, you can use the following description:

> Search recent X (Twitter) posts and retrieve post details with replies via Yahoo! Realtime Search (`search_realtime_posts`, `get_realtime_post_detail`). Intended as a complementary fallback when primary X post search tools return no or insufficient results. IMPORTANT: This service only indexes very recent, primarily Japanese-language posts; historical archives and non-Japanese queries are generally out of scope.

