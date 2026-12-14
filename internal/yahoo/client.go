package yahoo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultEndpoint is the internal Yahoo! Realtime Search JSON API endpoint.
	DefaultEndpoint = "https://search.yahoo.co.jp/realtime/api/v1/pagination"

	// DefaultDetailEndpoint is the Yahoo! Realtime Search post detail HTML endpoint.
	DefaultDetailEndpoint = "https://search.yahoo.co.jp/realtime/search/tweet/"

	// DefaultDetailAPIEndpoint is the internal Yahoo! Realtime Search post replies JSON endpoint.
	DefaultDetailAPIEndpoint = "https://search.yahoo.co.jp/realtime/api/v1/pagination/tweet/"

	// DefaultUserAgent mimics a standard desktop browser to avoid upstream rejections.
	DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

	// MaxResults is the maximum number of posts Yahoo! Realtime Search returns per page.
	MaxResults = 40

	// DefaultResults is used when Results is omitted or <= 0.
	DefaultResults = 20
)

// SearchRequest holds query parameters accepted by Yahoo! Realtime Search.
type SearchRequest struct {
	Query         string `json:"p"`
	SortMode      string `json:"md,omitempty"`
	Results       int    `json:"results,omitempty"`
	MediaType     string `json:"mtype,omitempty"`
	Start         int    `json:"start,omitempty"`
	OldestTweetID string `json:"oldest_tweet_id,omitempty"`
	Since         int64  `json:"since,omitempty"`
	Until         int64  `json:"until,omitempty"`
	IncludeRawUI  bool   `json:"include_raw_ui,omitempty"`
}

// Post represents a normalized post returned by Yahoo! Realtime Search,
// preserving incidental metadata returned by the upstream API.
type Post struct {
	ID                string `json:"id"`
	URL               string `json:"url"`
	DetailURL         string `json:"detail_url,omitempty"`
	DetailQuoteURL    string `json:"detail_quote_url,omitempty"`
	Text              string `json:"text"`
	CreatedAt         int64  `json:"created_at"`
	UserID            string `json:"user_id,omitempty"`
	UserURL           string `json:"user_url,omitempty"`
	Name              string `json:"name,omitempty"`
	ScreenName        string `json:"screen_name,omitempty"`
	ProfileImage      string `json:"profile_image,omitempty"`
	ReplyCount        int    `json:"reply_count"`
	RTCount           int    `json:"rt_count"`
	QTCount           int    `json:"qt_count"`
	LikesCount        int    `json:"likes_count"`
	URLs              any    `json:"urls,omitempty"`
	Hashtags          any    `json:"hashtags,omitempty"`
	HashtagURLs       any    `json:"hashtag_urls,omitempty"`
	Mentions          any    `json:"mentions,omitempty"`
	MentionURLs       any    `json:"mention_urls,omitempty"`
	ReplyMentions     any    `json:"reply_mentions,omitempty"`
	ReplyMentionURLs  any    `json:"reply_mention_urls,omitempty"`
	MediaType         any    `json:"media_type,omitempty"`
	Media             any    `json:"media,omitempty"`
	PossiblySensitive bool   `json:"possibly_sensitive,omitempty"`
	QuotedTweet       any    `json:"quoted_tweet,omitempty"`
	InReplyTo         any    `json:"in_reply_to,omitempty"`
	Badge             any    `json:"badge,omitempty"`
}

// SearchResponse represents the normalized response returned by the MCP tool.
type SearchResponse struct {
	Query                 string `json:"query"`
	TotalResultsAvailable int    `json:"total_results_available"`
	TotalResultsReturned  int    `json:"total_results_returned"`
	NextOldestTweetID     string `json:"next_oldest_tweet_id,omitempty"`
	Posts                 []Post `json:"posts"`
	MediaTweet            any    `json:"media_tweet,omitempty"`
}

// DetailRequest holds parameters for fetching a post detail and its replies.
type DetailRequest struct {
	TweetID       string `json:"tweet_id"`
	Results       int    `json:"results,omitempty"`
	Start         int    `json:"start,omitempty"`
	OldestTweetID string `json:"oldest_tweet_id,omitempty"`
	IncludeRawUI  bool   `json:"include_raw_ui,omitempty"`
}

// DetailResponse represents a target post and its replies from Yahoo! Realtime Search.
type DetailResponse struct {
	TweetID               string `json:"tweet_id"`
	Post                  *Post  `json:"post,omitempty"`
	TotalRepliesAvailable int    `json:"total_replies_available"`
	TotalRepliesReturned  int    `json:"total_replies_returned"`
	NextOldestTweetID     string `json:"next_oldest_tweet_id,omitempty"`
	Replies               []Post `json:"replies"`
}

// Client queries Yahoo! Realtime Search.
type Client struct {
	Endpoint          string
	DetailEndpoint    string
	DetailAPIEndpoint string
	UserAgent         string
	HTTPClient        *http.Client
}

// NewClient creates a Client with sensible defaults.
func NewClient() *Client {
	return &Client{
		Endpoint:          DefaultEndpoint,
		DetailEndpoint:    DefaultDetailEndpoint,
		DetailAPIEndpoint: DefaultDetailAPIEndpoint,
		UserAgent:         DefaultUserAgent,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

type rawEntry struct {
	ID                string          `json:"id"`
	URL               string          `json:"url"`
	DetailURL         string          `json:"detailUrl"`
	DetailQuoteURL    string          `json:"detailQuoteUrl"`
	Badge             json.RawMessage `json:"badge"`
	DisplayTextBody   string          `json:"displayTextBody"`
	DisplayText       string          `json:"displayText"`
	URLs              json.RawMessage `json:"urls"`
	Hashtags          json.RawMessage `json:"hashtags"`
	HashtagURLs       json.RawMessage `json:"hashtagUrls"`
	Mentions          json.RawMessage `json:"mentions"`
	MentionURLs       json.RawMessage `json:"mentionUrls"`
	ReplyMentions     json.RawMessage `json:"replyMentions"`
	ReplyMentionURLs  json.RawMessage `json:"replyMentionUrls"`
	CreatedAt         int64           `json:"createdAt"`
	ReplyCount        int             `json:"replyCount"`
	RTCount           int             `json:"rtCount"`
	QTCount           int             `json:"qtCount"`
	LikesCount        int             `json:"likesCount"`
	UserID            string          `json:"userId"`
	UserURL           string          `json:"userUrl"`
	Name              string          `json:"name"`
	ScreenName        string          `json:"screenName"`
	ProfileImage      string          `json:"profileImage"`
	MediaType         json.RawMessage `json:"mediaType"`
	Media             json.RawMessage `json:"media"`
	PossiblySensitive bool            `json:"possiblySensitive"`
	QuotedTweet       json.RawMessage `json:"quotedTweet"`
	InReplyTo         json.RawMessage `json:"inReplyTo"`
}

type rawTimeline struct {
	Head struct {
		TotalResultsAvailable int `json:"totalResultsAvailable"`
		TotalResultsReturned  int `json:"totalResultsReturned"`
	} `json:"head"`
	Entry      []rawEntry      `json:"entry"`
	MediaTweet json.RawMessage `json:"mediaTweet"`
}

type rawAPIResponse struct {
	Timeline rawTimeline `json:"timeline"`
}

// Search queries Yahoo! Realtime Search and returns normalized results.
func (c *Client) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	q := strings.TrimSpace(req.Query)
	if q == "" {
		return nil, fmt.Errorf("parameter 'p' (query) is required and must not be empty")
	}

	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint URL: %w", err)
	}

	params := u.Query()
	params.Set("p", q)

	switch strings.ToLower(strings.TrimSpace(req.SortMode)) {
	case "h":
		params.Set("md", "h")
	case "t", "":
		params.Set("md", "t")
	default:
		return nil, fmt.Errorf("invalid 'md' value %q: must be 't' (latest) or 'h' (hot)", req.SortMode)
	}

	results := req.Results
	if results <= 0 {
		results = DefaultResults
	}
	if results > MaxResults {
		results = MaxResults
	}
	params.Set("results", strconv.Itoa(results))

	if mt := strings.ToLower(strings.TrimSpace(req.MediaType)); mt != "" {
		if mt != "image" && mt != "video" {
			return nil, fmt.Errorf("invalid 'mtype' value %q: must be 'image' or 'video'", req.MediaType)
		}
		params.Set("mtype", mt)
	}

	if req.Start > 0 {
		params.Set("start", strconv.Itoa(req.Start))
	}
	if oid := strings.TrimSpace(req.OldestTweetID); oid != "" {
		params.Set("oldestTweetId", oid)
	}
	if req.Since > 0 {
		params.Set("since", strconv.FormatInt(req.Since, 10))
	}
	if req.Until > 0 {
		params.Set("until", strconv.FormatInt(req.Until, 10))
	}

	u.RawQuery = params.Encode()

	body, err := c.doGet(ctx, u.String(), "application/json")
	if err != nil {
		return nil, err
	}

	var raw rawAPIResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode upstream JSON: %w", err)
	}

	posts, lastID := normalizeEntries(raw.Timeline.Entry, req.IncludeRawUI)
	mediaTweet := decodeOptionalJSON(raw.Timeline.MediaTweet)
	if !req.IncludeRawUI {
		mediaTweet = sanitizeNestedValue(mediaTweet)
	}

	return &SearchResponse{
		Query:                 q,
		TotalResultsAvailable: raw.Timeline.Head.TotalResultsAvailable,
		TotalResultsReturned:  raw.Timeline.Head.TotalResultsReturned,
		NextOldestTweetID:     lastID,
		Posts:                 posts,
		MediaTweet:            mediaTweet,
	}, nil
}

// GetDetail fetches a target post (via __NEXT_DATA__) and/or its reply timeline.
func (c *Client) GetDetail(ctx context.Context, req DetailRequest) (*DetailResponse, error) {
	id := strings.TrimSpace(req.TweetID)
	if !isDigitsOnly(id) {
		return nil, fmt.Errorf("parameter 'tweet_id' is required and must be a numeric post ID")
	}

	results := req.Results
	if results <= 0 {
		results = DefaultResults
	}
	if results > MaxResults {
		results = MaxResults
	}

	// Use JSON pagination endpoint when fetching subsequent reply pages.
	if req.Start > 0 || strings.TrimSpace(req.OldestTweetID) != "" {
		base := c.DetailAPIEndpoint
		if base == "" {
			base = DefaultDetailAPIEndpoint
		}
		if !strings.HasSuffix(base, "/") {
			base += "/"
		}
		u, err := url.Parse(base + id)
		if err != nil {
			return nil, fmt.Errorf("invalid detail API endpoint URL: %w", err)
		}
		params := u.Query()
		params.Set("results", strconv.Itoa(results))
		if req.Start > 0 {
			params.Set("start", strconv.Itoa(req.Start))
		}
		if oid := strings.TrimSpace(req.OldestTweetID); oid != "" {
			params.Set("oldestTweetId", oid)
		}
		u.RawQuery = params.Encode()

		body, err := c.doGet(ctx, u.String(), "application/json")
		if err != nil {
			return nil, err
		}
		var raw rawAPIResponse
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, fmt.Errorf("decode upstream JSON: %w", err)
		}
		replies, lastID := normalizeEntries(raw.Timeline.Entry, req.IncludeRawUI)
		return &DetailResponse{
			TweetID:               id,
			TotalRepliesAvailable: raw.Timeline.Head.TotalResultsAvailable,
			TotalRepliesReturned:  raw.Timeline.Head.TotalResultsReturned,
			NextOldestTweetID:     lastID,
			Replies:               replies,
		}, nil
	}

	// Initial fetch: retrieve HTML detail page and extract __NEXT_DATA__ pageData.
	base := c.DetailEndpoint
	if base == "" {
		base = DefaultDetailEndpoint
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	u, err := url.Parse(base + id)
	if err != nil {
		return nil, fmt.Errorf("invalid detail endpoint URL: %w", err)
	}
	params := u.Query()
	params.Set("detail", "1")
	u.RawQuery = params.Encode()

	htmlBody, err := c.doGet(ctx, u.String(), "text/html,application/xhtml+xml")
	if err != nil {
		return nil, err
	}
	nextJSON, err := extractNextDataJSON(htmlBody)
	if err != nil {
		return nil, err
	}

	var nextData struct {
		Props struct {
			PageProps struct {
				PageData struct {
					BestTweet *rawEntry   `json:"bestTweet"`
					Timeline  rawTimeline `json:"timeline"`
				} `json:"pageData"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(nextJSON, &nextData); err != nil {
		return nil, fmt.Errorf("decode __NEXT_DATA__ JSON: %w", err)
	}

	pd := nextData.Props.PageProps.PageData
	var targetPost *Post
	if pd.BestTweet != nil && pd.BestTweet.ID != "" {
		p := toPost(*pd.BestTweet, req.IncludeRawUI)
		targetPost = &p
	}

	entries := pd.Timeline.Entry
	if len(entries) > results {
		entries = entries[:results]
	}
	replies, lastID := normalizeEntries(entries, req.IncludeRawUI)

	return &DetailResponse{
		TweetID:               id,
		Post:                  targetPost,
		TotalRepliesAvailable: pd.Timeline.Head.TotalResultsAvailable,
		TotalRepliesReturned:  len(replies),
		NextOldestTweetID:     lastID,
		Replies:               replies,
	}, nil
}

func (c *Client) doGet(ctx context.Context, rawURL, accept string) ([]byte, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	ua := c.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	httpReq.Header.Set("User-Agent", ua)
	if accept != "" {
		httpReq.Header.Set("Accept", accept)
	}

	hc := c.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("upstream request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read upstream response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("upstream returned HTTP %d: %s", resp.StatusCode, snippet)
	}
	return body, nil
}

func normalizeEntries(entries []rawEntry, includeRawUI bool) ([]Post, string) {
	posts := make([]Post, 0, len(entries))
	var lastID string
	for _, e := range entries {
		posts = append(posts, toPost(e, includeRawUI))
		if e.ID != "" {
			lastID = e.ID
		}
	}
	return posts, lastID
}

func toPost(e rawEntry, includeRawUI bool) Post {
	text := e.DisplayTextBody
	if text == "" {
		text = e.DisplayText
	}
	p := Post{
		ID:                e.ID,
		URL:               e.URL,
		DetailURL:         e.DetailURL,
		DetailQuoteURL:    e.DetailQuoteURL,
		Text:              cleanHighlightMarkers(text),
		CreatedAt:         e.CreatedAt,
		UserID:            e.UserID,
		UserURL:           e.UserURL,
		Name:              e.Name,
		ScreenName:        e.ScreenName,
		ProfileImage:      e.ProfileImage,
		ReplyCount:        e.ReplyCount,
		RTCount:           e.RTCount,
		QTCount:           e.QTCount,
		LikesCount:        e.LikesCount,
		URLs:              decodeOptionalJSON(e.URLs),
		Hashtags:          decodeOptionalJSON(e.Hashtags),
		HashtagURLs:       decodeOptionalJSON(e.HashtagURLs),
		Mentions:          decodeOptionalJSON(e.Mentions),
		MentionURLs:       decodeOptionalJSON(e.MentionURLs),
		ReplyMentions:     decodeOptionalJSON(e.ReplyMentions),
		ReplyMentionURLs:  decodeOptionalJSON(e.ReplyMentionURLs),
		MediaType:         decodeOptionalJSON(e.MediaType),
		Media:             decodeOptionalJSON(e.Media),
		PossiblySensitive: e.PossiblySensitive,
		QuotedTweet:       decodeOptionalJSON(e.QuotedTweet),
		InReplyTo:         decodeOptionalJSON(e.InReplyTo),
		Badge:             decodeOptionalJSON(e.Badge),
	}
	if !includeRawUI {
		p.DetailURL = ""
		p.DetailQuoteURL = ""
		p.ProfileImage = ""
		p.HashtagURLs = nil
		p.Badge = nil
		p.URL = stripTrackingParams(p.URL)
		p.UserURL = stripTrackingParams(p.UserURL)
		p.URLs = sanitizeNestedValue(p.URLs)
		p.MentionURLs = sanitizeNestedValue(p.MentionURLs)
		p.ReplyMentionURLs = sanitizeNestedValue(p.ReplyMentionURLs)
		p.Media = sanitizeNestedValue(p.Media)
		p.QuotedTweet = sanitizeNestedValue(p.QuotedTweet)
		p.InReplyTo = sanitizeNestedValue(p.InReplyTo)
	}
	return p
}

func stripTrackingParams(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.RawQuery == "" {
		return raw
	}
	q := parsed.Query()
	changed := false
	for k := range q {
		if strings.HasPrefix(strings.ToLower(k), "utm_") {
			q.Del(k)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

func sanitizeNestedValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		if val == nil {
			return nil
		}
		out := make(map[string]any, len(val))
		for k, child := range val {
			switch k {
			case "detail_url", "detailUrl", "detail_quote_url", "detailQuoteUrl",
				"hashtag_urls", "hashtagUrls", "badge",
				"profile_image", "profileImage",
				"thumbnailImageUrl", "thumbnail_image_url",
				"metaImageUrl", "meta_image_url",
				"display_name_color", "displayNameColor",
				"user_icon_url", "userIconUrl", "icon_url", "iconUrl":
				continue
			case "createdAt":
				k = "created_at"
			case "screenName":
				k = "screen_name"
			case "userId":
				k = "user_id"
			case "userUrl":
				k = "user_url"
			case "displayTextBody":
				k = "text"
			case "replyCount":
				k = "reply_count"
			case "rtCount":
				k = "rt_count"
			case "qtCount":
				k = "qt_count"
			case "likesCount":
				k = "likes_count"
			case "mediaUrl":
				k = "media_url"
			}
			out[k] = sanitizeNestedValue(child)
		}
		return out
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			out = append(out, sanitizeNestedValue(item))
		}
		return out
	case string:
		if (strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://")) && strings.Contains(val, "utm_") {
			return stripTrackingParams(val)
		}
		return val
	default:
		return v
	}
}

func extractNextDataJSON(html []byte) ([]byte, error) {
	marker := []byte(`id="__NEXT_DATA__"`)
	idx := bytes.Index(html, marker)
	if idx < 0 {
		return nil, fmt.Errorf("detail page did not contain __NEXT_DATA__")
	}
	rest := html[idx+len(marker):]
	gt := bytes.IndexByte(rest, '>')
	if gt < 0 {
		return nil, fmt.Errorf("malformed __NEXT_DATA__ script tag")
	}
	rest = rest[gt+1:]
	end := bytes.Index(rest, []byte("</script>"))
	if end < 0 {
		return nil, fmt.Errorf("unterminated __NEXT_DATA__ script tag")
	}
	return bytes.TrimSpace(rest[:end]), nil
}

func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decodeOptionalJSON(b json.RawMessage) any {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" || s == "[]" || s == "{}" {
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}
	return v
}

// cleanHighlightMarkers removes Yahoo! Realtime Search's \tSTART\t and \tEND\t highlight markers.
func cleanHighlightMarkers(s string) string {
	s = strings.ReplaceAll(s, "\tSTART\t", "")
	s = strings.ReplaceAll(s, "\tEND\t", "")
	return s
}
