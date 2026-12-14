package yahoo

import (
	"context"
	"encoding/json"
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
		IncludeRawUI:  true,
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
	if p.Hashtags == nil || p.URLs == nil || p.QuotedTweet == nil {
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

func TestGetDetailParsesNextData(t *testing.T) {
	var gotPath string
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><script id="__NEXT_DATA__" type="application/json">{
			"props": {
				"pageProps": {
					"pageData": {
						"bestTweet": {
							"id": "1234567890",
							"url": "https://x.com/example_user/status/1234567890",
							"displayTextBody": "元の投稿 \tSTART\t天気予報\tEND\t",
							"createdAt": 1700000000,
							"name": "テスト投稿者",
							"screenName": "example_user",
							"replyCount": 2
						},
						"timeline": {
							"head": {"totalResultsAvailable": 2, "totalResultsReturned": 2},
							"entry": [
								{
									"id": "1234567891",
									"url": "https://x.com/reply_user_1/status/1234567891",
									"displayTextBody": "返信その1",
									"createdAt": 1700000010,
									"screenName": "reply_user_1"
								},
								{
									"id": "1234567892",
									"url": "https://x.com/reply_user_2/status/1234567892",
									"displayTextBody": "返信その2",
									"createdAt": 1700000020,
									"screenName": "reply_user_2"
								}
							]
						}
					}
				}
			}
		}</script></body></html>`))
	}))
	defer ts.Close()

	c := &Client{
		DetailEndpoint: ts.URL + "/realtime/search/tweet/",
		UserAgent:      "test-agent/1.0",
		HTTPClient:     ts.Client(),
	}

	res, err := c.GetDetail(context.Background(), DetailRequest{TweetID: "1234567890"})
	if err != nil {
		t.Fatalf("GetDetail() unexpected error: %v", err)
	}
	if gotPath != "/realtime/search/tweet/1234567890" || !strings.Contains(gotQuery, "detail=1") {
		t.Fatalf("unexpected detail request path=%q query=%q", gotPath, gotQuery)
	}
	if res.Post == nil || res.Post.ID != "1234567890" || res.Post.Text != "元の投稿 天気予報" {
		t.Fatalf("unexpected target post: %+v", res.Post)
	}
	if res.TotalRepliesAvailable != 2 || res.TotalRepliesReturned != 2 || len(res.Replies) != 2 {
		t.Fatalf("unexpected replies count: %+v", res)
	}
	if res.NextOldestTweetID != "1234567892" {
		t.Fatalf("NextOldestTweetID = %q, want 1234567892", res.NextOldestTweetID)
	}
}

func TestGetDetailPaginationUsesJSONAPI(t *testing.T) {
	var gotPath string
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"timeline": {
				"head": {"totalResultsAvailable": 5, "totalResultsReturned": 1},
				"entry": [{
					"id": "1234567899",
					"url": "https://x.com/reply_user_3/status/1234567899",
					"displayTextBody": "追加の返信",
					"createdAt": 1700000030
				}]
			}
		}`))
	}))
	defer ts.Close()

	c := &Client{
		DetailAPIEndpoint: ts.URL + "/realtime/api/v1/pagination/tweet/",
		UserAgent:         "test-agent/1.0",
		HTTPClient:        ts.Client(),
	}

	res, err := c.GetDetail(context.Background(), DetailRequest{
		TweetID:       "1234567890",
		Results:       10,
		Start:         3,
		OldestTweetID: "1234567892",
	})
	if err != nil {
		t.Fatalf("GetDetail() pagination unexpected error: %v", err)
	}
	if gotPath != "/realtime/api/v1/pagination/tweet/1234567890" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	for _, want := range []string{"results=10", "start=3", "oldestTweetId=1234567892"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
	if res.Post != nil || len(res.Replies) != 1 || res.Replies[0].Text != "追加の返信" {
		t.Fatalf("unexpected pagination result: %+v", res)
	}
}

func TestGetDetailValidationAndErrors(t *testing.T) {
	c := NewClient()
	for _, bad := range []string{"", "   ", "abc123", "123/456"} {
		if _, err := c.GetDetail(context.Background(), DetailRequest{TweetID: bad}); err == nil {
			t.Fatalf("expected error for invalid tweet_id %q", bad)
		}
	}

	tsNoNextData := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body>no next data</body></html>`))
	}))
	defer tsNoNextData.Close()
	c.DetailEndpoint = tsNoNextData.URL + "/"
	c.HTTPClient = tsNoNextData.Client()

	if _, err := c.GetDetail(context.Background(), DetailRequest{TweetID: "1234567890"}); err == nil {
		t.Fatal("expected error when __NEXT_DATA__ is missing")
	}
}

func TestSearchSanitizesUIAndTrackingByDefault(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"timeline": {
				"head": {"totalResultsAvailable": 1, "totalResultsReturned": 1},
				"entry": [{
					"id": "20001",
					"url": "https://x.com/alice/status/20001?utm_source=yjrealtime&utm_medium=search",
					"detailUrl": "/realtime/search/tweet/20001?detail=1",
					"displayTextBody": "テスト投稿",
					"createdAt": 1700000000,
					"userUrl": "https://x.com/alice?utm_source=yjrealtime&utm_medium=search",
					"profileImage": "https://pbs.twimg.com/profile_images/1.jpg",
					"badge": "blue",
					"mentionUrls": {"bob": "https://x.com/bob?utm_source=yjrealtime&utm_medium=search"},
					"media": [{"item": {"mediaUrl": "https://pbs.twimg.com/media/1.jpg", "thumbnailImageUrl": "https://rts-pctr.c.yimg.jp/t.jpg", "metaImageUrl": "https://rts-pctr.c.yimg.jp/m.jpg"}}],
					"quotedTweet": {"id": "20002", "detailUrl": "/realtime/search/tweet/20002", "profileImage": "https://pbs.twimg.com/2.jpg", "badge": "gold", "userUrl": "https://x.com/bob?utm_source=yjrealtime"}
				}]
			}
		}`))
	}))
	defer ts.Close()

	c := NewClient()
	c.Endpoint = ts.URL
	c.HTTPClient = ts.Client()

	res, err := c.Search(context.Background(), SearchRequest{Query: "テスト"})
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	s := string(b)
	for _, forbidden := range []string{"detail_url", "detailUrl", "profile_image", "profileImage", "badge", "thumbnailImageUrl", "metaImageUrl", "utm_source", "utm_medium"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("expected %q to be stripped by default, got: %s", forbidden, s)
		}
	}
	if !strings.Contains(s, `"https://x.com/alice/status/20001"`) || !strings.Contains(s, `"https://x.com/bob"`) {
		t.Fatalf("expected clean URLs to be preserved, got: %s", s)
	}
}
