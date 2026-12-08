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
