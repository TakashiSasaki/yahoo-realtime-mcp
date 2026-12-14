package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/version"
	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/yahoo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverInstructions = "Yahoo! Realtime Search MCP server. Use as a complementary fallback when primary X (Twitter) post search returns no or insufficient results. Note that Yahoo! Realtime Search only indexes very recent, primarily Japanese-language posts."

const searchToolDescription = "Search recent X (Twitter) posts via Yahoo! Realtime Search as a complementary fallback when primary X search tools return no or insufficient results. IMPORTANT: This service only indexes very recent, primarily Japanese-language posts; historical archives and non-Japanese queries are generally out of scope. Engagement counts (likes_count, rt_count, reply_count) reflect index-time snapshots and often appear as 0 on newly indexed posts; fetch individual posts via X-Scraper for live counts. Use operators like -RT, OR, ID:username, URL:domain to filter boilerplate reposts. Uses an unofficial Yahoo! Japan endpoint."

const detailToolDescription = "Fetch a specific X (Twitter) post and its recent replies via Yahoo! Realtime Search as a complementary fallback when primary X tools fail. IMPORTANT: This service only indexes very recent, primarily Japanese-language posts; older posts or non-Japanese threads are generally unavailable. Uses an unofficial Yahoo! Japan endpoint."

type searchInput struct {
	P             string `json:"p" jsonschema:"Search query string. Supports operators such as OR, -exclude, ID:username, @username, #hashtag, and URL:domain."`
	MD            string `json:"md,omitempty" jsonschema:"Sort order: 't' for latest/chronological (default) or 'h' for hot/trending."`
	Results       int    `json:"results,omitempty" jsonschema:"Maximum number of posts to return (1-40, default 20)."`
	MType         string `json:"mtype,omitempty" jsonschema:"Filter by media type: 'image' or 'video'."`
	Start         int    `json:"start,omitempty" jsonschema:"1-based result offset for pagination."`
	OldestTweetID string `json:"oldest_tweet_id,omitempty" jsonschema:"Cursor post ID (oldestTweetId) from a previous response's next_oldest_tweet_id to fetch older posts."`
	Since         int64  `json:"since,omitempty" jsonschema:"Unix timestamp (seconds) lower bound for post creation time."`
	Until         int64  `json:"until,omitempty" jsonschema:"Unix timestamp (seconds) upper bound for post creation time."`
	IncludeRawUI  bool   `json:"include_raw_ui,omitempty" jsonschema:"Opt-in: include Yahoo! internal UI/avatar/tracking fields (detail_url, profile_image, badge, thumbnailImageUrl, metaImageUrl, utm_* params). Defaults to false."`
}

type detailInput struct {
	TweetID       string `json:"tweet_id" jsonschema:"Numeric X post ID (e.g. from search_realtime_posts's id field)."`
	Results       int    `json:"results,omitempty" jsonschema:"Maximum number of replies to return (1-40, default 20)."`
	Start         int    `json:"start,omitempty" jsonschema:"1-based reply offset for pagination."`
	OldestTweetID string `json:"oldest_tweet_id,omitempty" jsonschema:"Cursor reply ID (oldestTweetId) from a previous detail response's next_oldest_tweet_id to fetch older replies."`
	IncludeRawUI  bool   `json:"include_raw_ui,omitempty" jsonschema:"Opt-in: include Yahoo! internal UI/avatar/tracking fields. Defaults to false."`
}

// NewMCPServer creates an MCP server instance backed by the given Yahoo client.
func NewMCPServer(client *yahoo.Client) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "yahoo-realtime-mcp",
		Title:   "Yahoo! Realtime Search",
		Version: version.String(),
	}, &mcp.ServerOptions{
		Instructions: serverInstructions,
	})

	falseVal := false
	trueVal := true
	readOnlyAnnotations := &mcp.ToolAnnotations{
		ReadOnlyHint:    true,
		DestructiveHint: &falseVal,
		IdempotentHint:  true,
		OpenWorldHint:   &trueVal,
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_realtime_posts",
		Title:       "Search Recent Japanese X Posts (Yahoo! Realtime Search)",
		Description: searchToolDescription,
		Annotations: readOnlyAnnotations,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		res, err := client.Search(ctx, yahoo.SearchRequest{
			Query:         in.P,
			SortMode:      in.MD,
			Results:       in.Results,
			MediaType:     in.MType,
			Start:         in.Start,
			OldestTweetID: in.OldestTweetID,
			Since:         in.Since,
			Until:         in.Until,
			IncludeRawUI:  in.IncludeRawUI,
		})
		if err != nil {
			log.Printf("tool=search_realtime_posts status=error duration=%s err=%v", time.Since(start).Round(time.Millisecond), err)
			return nil, nil, err
		}
		log.Printf("tool=search_realtime_posts status=ok returned=%d available=%d duration=%s", res.TotalResultsReturned, res.TotalResultsAvailable, time.Since(start).Round(time.Millisecond))
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: string(b)},
			},
		}, nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_realtime_post_detail",
		Title:       "Get Recent Japanese X Post Detail & Replies (Yahoo! Realtime Search)",
		Description: detailToolDescription,
		Annotations: readOnlyAnnotations,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in detailInput) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		res, err := client.GetDetail(ctx, yahoo.DetailRequest{
			TweetID:       in.TweetID,
			Results:       in.Results,
			Start:         in.Start,
			OldestTweetID: in.OldestTweetID,
			IncludeRawUI:  in.IncludeRawUI,
		})
		if err != nil {
			log.Printf("tool=get_realtime_post_detail status=error tweet_id=%q duration=%s err=%v", in.TweetID, time.Since(start).Round(time.Millisecond), err)
			return nil, nil, err
		}
		log.Printf("tool=get_realtime_post_detail status=ok tweet_id=%q has_post=%t replies=%d duration=%s", res.TweetID, res.Post != nil, len(res.Replies), time.Since(start).Round(time.Millisecond))
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: string(b)},
			},
		}, nil, nil
	})

	return s
}

// ServeStdio serves the MCP protocol over standard input/output.
func ServeStdio(ctx context.Context, client *yahoo.Client) error {
	return NewMCPServer(client).Run(ctx, &mcp.StdioTransport{})
}

// NewHTTPHandler returns an http.Handler serving /mcp (Streamable HTTP) and /healthz.
func NewHTTPHandler(client *yahoo.Client) http.Handler {
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return NewMCPServer(client)
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "ok",
			"version": version.String(),
		})
	})
	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"oauth_not_configured"}`))
	})
	mux.HandleFunc("/.well-known/oauth-protected-resource/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"oauth_not_configured"}`))
	})
	mux.Handle("/mcp", streamable)
	mux.Handle("/mcp/", streamable)
	return mux
}
