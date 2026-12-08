package yahoo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchBuildsParamsAndCleansText(t *testing.T) {
	var gotQuery string
	var gotUA string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"timeline": {
				"head": {"totalResultsAvailable": 12, "totalResultsReturned": 1},
				"entry": [{
					"id": "12345",
					"url": "https://x.com/user/status/12345",
					"detailUrl": "/realtime/search/tweet/12345?detail=1",
					"detailQuoteUrl": "/realtime/search/tweet/12345?detail=1&tl=quote",
					"displayTextBody": "テスト \tSTART\t検索キーワード\tEND\t の投稿",
					"createdAt": 1796640959,
					"userId": "999",
					"userUrl": "https://x.com/user",
					"name": "テストユーザー",
					"screenName": "test_user",
					"hashtags": ["テスト"],
					"urls": [{"expandedUrl": "https://example.com/article"}],
					"mediaType": ["image"],
					"quotedTweet": {"id": "10001"},
					"replyCount": 1,
					"rtCount": 2,
					"qtCount": 3,
					"likesCount": 4
				}]
			}
		}`))
	}))
	defer ts.Close()

	c := &Client{
		Endpoint:   ts.URL,
		UserAgent:  "test-agent/1.0",
		HTTPClient: ts.Client(),
	}

	res, err := c.Search(context.Background(), SearchRequest{
		Query:         "検索キーワード",
		SortMode:      "h",
		Results:       99, // should clamp to 40
		MediaType:     "image",
		Start:         21,
		OldestTweetID: "12340",
		Since:         1700000000,
		Until:         1700001000,
	})
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if gotUA != "test-agent/1.0" {
		t.Fatalf("User-Agent = %q, want test-agent/1.0", gotUA)
	}
	for _, want := range []string{"md=h", "results=40", "mtype=image", "start=21", "oldestTweetId=12340", "since=1700000000", "until=1700001000"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
	if res.TotalResultsAvailable != 12 || res.TotalResultsReturned != 1 {
		t.Fatalf("unexpected head counts: %+v", res)
	}
	if res.NextOldestTweetID != "12345" {
		t.Fatalf("NextOldestTweetID = %q, want 12345", res.NextOldestTweetID)
	}
	if len(res.Posts) != 1 || res.Posts[0].Text != "テスト 検索キーワード の投稿" {
		t.Fatalf("unexpected posts: %+v", res.Posts)
	}
	p := res.Posts[0]
	if p.Name != "テストユーザー" || p.ScreenName != "test_user" || p.DetailURL != "/realtime/search/tweet/12345?detail=1" {
		t.Fatalf("missing author/detail metadata: %+v", p)
	}
	if len(p.Hashtags) != 1 || p.Hashtags[0] != "テスト" || len(p.URLs) == 0 || len(p.QuotedTweet) == 0 {
		t.Fatalf("missing incidental metadata: %+v", p)
	}
}

func TestSearchValidationAndHTTPError(t *testing.T) {
	c := NewClient()
	if _, err := c.Search(context.Background(), SearchRequest{Query: "   "}); err == nil {
		t.Fatal("expected error for empty query")
	}
	if _, err := c.Search(context.Background(), SearchRequest{Query: "test", SortMode: "invalid"}); err == nil {
		t.Fatal("expected error for invalid md")
	}
	if _, err := c.Search(context.Background(), SearchRequest{Query: "test", MediaType: "audio"}); err == nil {
		t.Fatal("expected error for invalid mtype")
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer ts.Close()
	c.Endpoint = ts.URL
	c.HTTPClient = ts.Client()

	if _, err := c.Search(context.Background(), SearchRequest{Query: "test"}); err == nil {
		t.Fatal("expected error for HTTP 429")
	}

	tsInvalidJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{invalid-json`))
	}))
	defer tsInvalidJSON.Close()
	c.Endpoint = tsInvalidJSON.URL
	c.HTTPClient = tsInvalidJSON.Client()

	if _, err := c.Search(context.Background(), SearchRequest{Query: "test"}); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestSearchDefaultsAndDisplayTextFallback(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"timeline": {
				"head": {"totalResultsAvailable": 1, "totalResultsReturned": 1},
				"entry": [{
					"id": "777",
					"url": "https://example.com/post/777",
					"displayText": "\tSTART\t天気予報\tEND\t",
					"createdAt": 1700000000
				}]
			}
		}`))
	}))
	defer ts.Close()

	c := &Client{
		Endpoint:   ts.URL,
		UserAgent:  "test-agent/1.0",
		HTTPClient: ts.Client(),
	}
	res, err := c.Search(context.Background(), SearchRequest{Query: "天気予報"})
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if !strings.Contains(gotQuery, "md=t") || !strings.Contains(gotQuery, "results=20") {
		t.Fatalf("expected default md=t and results=20 in %q", gotQuery)
	}
	if len(res.Posts) != 1 || res.Posts[0].Text != "天気予報" {
		t.Fatalf("unexpected fallback post text: %+v", res.Posts)
	}
}
