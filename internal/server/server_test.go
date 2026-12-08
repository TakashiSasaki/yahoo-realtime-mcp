package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/yahoo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHealthzAndMCPTool(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/realtime/search/tweet/") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><script id="__NEXT_DATA__" type="application/json">{
				"props": {"pageProps": {"pageData": {
					"bestTweet": {"id": "555", "url": "https://x.com/test/status/555", "displayTextBody": "元投稿", "createdAt": 1796640959},
					"timeline": {"head": {"totalResultsAvailable": 1, "totalResultsReturned": 1}, "entry": [
						{"id": "556", "url": "https://x.com/reply/status/556", "displayTextBody": "返信投稿", "createdAt": 1796640960}
					]}
				}}}
			}</script></body></html>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"timeline": {
				"head": {"totalResultsAvailable": 1, "totalResultsReturned": 1},
				"entry": [{
					"id": "555",
					"url": "https://x.com/test/status/555",
					"displayTextBody": "\tSTART\t天気予報\tEND\t",
					"createdAt": 1796640959
				}]
			}
		}`))
	}))
	defer upstream.Close()

	client := &yahoo.Client{
		Endpoint:          upstream.URL + "/realtime/api/v1/pagination",
		DetailEndpoint:    upstream.URL + "/realtime/search/tweet/",
		DetailAPIEndpoint: upstream.URL + "/realtime/api/v1/pagination/tweet/",
		UserAgent:         "test",
		HTTPClient:        upstream.Client(),
	}

	handler := NewHTTPHandler(client)
	srv := httptest.NewServer(handler)
	defer srv.Close()

	// 1. Check /healthz
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
	}

	// 1b. Check /.well-known/oauth-protected-resource/mcp returns JSON 404
	oauthResp, err := http.Get(srv.URL + "/.well-known/oauth-protected-resource/mcp")
	if err != nil {
		t.Fatalf("GET /.well-known/oauth-protected-resource/mcp: %v", err)
	}
	defer oauthResp.Body.Close()
	if oauthResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /.well-known/oauth-protected-resource/mcp status = %d, want 404", oauthResp.StatusCode)
	}

	// 2. Connect via MCP StreamableClientTransport
	ctx := context.Background()
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0.1.0"}, nil)
	session, err := mcpClient.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatalf("MCP Connect: %v", err)
	}
	defer session.Close()

	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(toolsRes.Tools) != 2 {
		t.Fatalf("expected 2 tools, got %d: %+v", len(toolsRes.Tools), toolsRes.Tools)
	}
	for _, tool := range toolsRes.Tools {
		if !strings.Contains(tool.Description, "Japanese") || !strings.Contains(tool.Description, "recent") {
			t.Fatalf("tool %q description missing expected scope warnings: %q", tool.Name, tool.Description)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("tool %q missing ReadOnlyHint=true annotation: %+v", tool.Name, tool.Annotations)
		}
	}

	callRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_realtime_posts",
		Arguments: map[string]any{"p": "天気予報", "results": 5},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(callRes.Content) == 0 {
		t.Fatal("empty tool result content")
	}
	txt, ok := callRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected content type: %T", callRes.Content[0])
	}
	var parsed yahoo.SearchResponse
	if err := json.Unmarshal([]byte(txt.Text), &parsed); err != nil {
		t.Fatalf("unmarshal tool output: %v", err)
	}
	if len(parsed.Posts) != 1 || parsed.Posts[0].Text != "天気予報" {
		t.Fatalf("unexpected parsed output: %+v", parsed)
	}

	// 3. Empty query should fail tool validation
	errRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_realtime_posts",
		Arguments: map[string]any{"p": "   "},
	})
	if err == nil && (errRes == nil || !errRes.IsError) {
		t.Fatalf("expected error for empty query, got err=%v res=%+v", err, errRes)
	}

	// 4. Call get_realtime_post_detail
	detailCallRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_realtime_post_detail",
		Arguments: map[string]any{"tweet_id": "555"},
	})
	if err != nil {
		t.Fatalf("CallTool get_realtime_post_detail: %v", err)
	}
	detailTxt, ok := detailCallRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected detail content type: %T", detailCallRes.Content[0])
	}
	var parsedDetail yahoo.DetailResponse
	if err := json.Unmarshal([]byte(detailTxt.Text), &parsedDetail); err != nil {
		t.Fatalf("unmarshal detail output: %v", err)
	}
	if parsedDetail.Post == nil || parsedDetail.Post.Text != "元投稿" || len(parsedDetail.Replies) != 1 || parsedDetail.Replies[0].Text != "返信投稿" {
		t.Fatalf("unexpected detail output: %+v", parsedDetail)
	}

	// 5. Invalid tweet_id should fail validation
	badDetailRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_realtime_post_detail",
		Arguments: map[string]any{"tweet_id": "invalid-id"},
	})
	if err == nil && (badDetailRes == nil || !badDetailRes.IsError) {
		t.Fatalf("expected error for invalid tweet_id, got err=%v res=%+v", err, badDetailRes)
	}
}
