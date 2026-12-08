package yahoo

import (
	"context"
	"net/http"
	"net/http/httptest"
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
					"displayTextBody": "テスト \tSTART\t愛媛大学\tEND\t の投稿",
					"createdAt": 1796640959,
					"userId": "999",
					"userUrl": "https://x.com/user",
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
		Query:         "愛媛大学",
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
		if !contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
	if res.TotalResultsAvailable != 12 || res.TotalResultsReturned != 1 {
		t.Fatalf("unexpected head counts: %+v", res)
	}
	if res.NextOldestTweetID != "12345" {
		t.Fatalf("NextOldestTweetID = %q, want 12345", res.NextOldestTweetID)
	}
	if len(res.Posts) != 1 || res.Posts[0].Text != "テスト 愛媛大学 の投稿" {
		t.Fatalf("unexpected posts: %+v", res.Posts)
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
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
