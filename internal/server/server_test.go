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
		Endpoint:   upstream.URL,
		UserAgent:  "test",
		HTTPClient: upstream.Client(),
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
	if len(toolsRes.Tools) != 1 || toolsRes.Tools[0].Name != "search_realtime_posts" {
		t.Fatalf("unexpected tools: %+v", toolsRes.Tools)
	}
	desc := toolsRes.Tools[0].Description
	if !strings.Contains(desc, "Japanese") || !strings.Contains(desc, "recent") {
		t.Fatalf("tool description missing expected scope warnings: %q", desc)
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
}
