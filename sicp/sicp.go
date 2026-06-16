// Package sicp is the library behind the sicp command line:
// the HTTP client, request shaping, and the typed data models for sicp.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public site throws under load.
// Build your endpoint calls and JSON decoding on top of it.
package sicp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to sicp. A real, honest
// User-Agent is both polite and the thing most likely to keep you unblocked.
const DefaultUserAgent = "sicp/dev (+https://github.com/tamnd/sicp-cli)"

// Host is the site this client talks to, and the host the URI driver in
// domain.go claims.
const Host = "sarabander.github.io"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to sicp over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 200ms
// minimum gap between requests, and five retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
	}
}

// chapRe matches chapter links in the SICP index page.
// Example: href="Chapter-1.xhtml#Chapter-1" target="_parent">1 Building Abstractions with Procedures</a>
var chapRe = regexp.MustCompile(`href="(Chapter-(\d+)\.xhtml#[^"]+)"[^>]*>(\d+ [^<]+)</a>`)

// Chapters fetches the SICP index page and returns all chapters.
func (c *Client) Chapters(ctx context.Context) ([]*Chapter, error) {
	body, err := c.Get(ctx, BaseURL+"/sicp/html/index.xhtml")
	if err != nil {
		return nil, err
	}
	html := string(body)
	var chapters []*Chapter
	rank := 1
	for _, m := range chapRe.FindAllStringSubmatch(html, -1) {
		// m[1] = "Chapter-1.xhtml#Chapter-1", m[2] = "1", m[3] = "1 Building Abstractions with Procedures"
		num, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		title := strings.TrimSpace(strings.TrimPrefix(m[3], m[2]+" "))
		url := BaseURL + "/sicp/html/" + strings.Split(m[1], "#")[0]
		chapters = append(chapters, &Chapter{
			Rank:   rank,
			Number: num,
			Title:  title,
			URL:    url,
		})
		rank++
	}
	return chapters, nil
}

// sectionRe matches section headings like "1.1.1 The Elements of Programming".
var sectionRe = regexp.MustCompile(`<h[23][^>]*>([0-9]+\.[0-9.]*)\s+([^<]+)</h[23]>`)

// ReadSection fetches a chapter page and extracts the section matching id (e.g. "1.1.1").
func (c *Client) ReadSection(ctx context.Context, id string) (*Section, error) {
	// Determine which chapter to fetch: take the first number.
	parts := strings.SplitN(id, ".", 2)
	if len(parts) == 0 || parts[0] == "" {
		return nil, fmt.Errorf("invalid section id %q", id)
	}
	chapterURL := BaseURL + "/sicp/html/Chapter-" + parts[0] + ".xhtml"
	body, err := c.Get(ctx, chapterURL)
	if err != nil {
		return nil, err
	}
	html := string(body)
	for _, m := range sectionRe.FindAllStringSubmatch(html, -1) {
		if m[1] == id {
			title := strings.TrimSpace(m[2])
			// Extract a text snippet around the heading match.
			idx := strings.Index(html, m[0])
			snippet := ""
			if idx >= 0 {
				end := idx + 2000
				if end > len(html) {
					end = len(html)
				}
				snippet = cleanText(html[idx:end], 800)
			}
			return &Section{
				ID:    id,
				Title: title,
				URL:   chapterURL + "#" + strings.ReplaceAll(id, ".", "_"),
				Body:  snippet,
			}, nil
		}
	}
	return nil, fmt.Errorf("section %q not found", id)
}

// Search searches ToC titles for query (case-insensitive) and returns matching chapters.
func (c *Client) Search(ctx context.Context, query string) ([]*SearchResult, error) {
	chapters, err := c.Chapters(ctx)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var results []*SearchResult
	rank := 1
	for _, ch := range chapters {
		if strings.Contains(strings.ToLower(ch.Title), q) {
			results = append(results, &SearchResult{
				Rank:  rank,
				ID:    strconv.Itoa(ch.Number),
				Title: ch.Title,
				URL:   ch.URL,
			})
			rank++
		}
	}
	return results, nil
}

// SiteInfo fetches the chapter count and returns site stats.
func (c *Client) SiteInfo(ctx context.Context) (*Info, error) {
	chapters, err := c.Chapters(ctx)
	if err != nil {
		return nil, err
	}
	return &Info{
		Site:     Host,
		Chapters: len(chapters),
		Source:   BaseURL + "/sicp/html/index.xhtml",
	}, nil
}

// cleanText strips HTML tags and trims to maxChars.
func cleanText(html string, maxChars int) string {
	s := tagRE.ReplaceAllString(html, " ")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxChars {
		s = s[:maxChars]
	}
	return s
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	return min(time.Duration(attempt)*500*time.Millisecond, 5*time.Second)
}

// Page is the scaffold's one example record: a single page, addressed by the
// path that names it on sicp.com. It is a stand-in for the typed records you
// will model from the real sicp endpoints. The kit struct tags make it
// addressable as a resource URI (see domain.go): ID is the URI id, and Body is
// the long text `sicp cat` and the Markdown export print.
type Page struct {
	ID    string `json:"id" kit:"id"`
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty" kit:"body"`
}

// GetPage fetches one page by its path (for example "wiki/Go") and returns it as
// a record. The scaffold keeps a plain-text preview of the response as the body;
// replace the parsing with the real fields once you know the endpoint's shape.
func (c *Client) GetPage(ctx context.Context, path string) (*Page, error) {
	path = strings.Trim(path, "/")
	url := BaseURL + "/" + path
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	return &Page{ID: path, URL: url, Title: path, Body: pageText(body)}, nil
}

// PageLinks fetches a page and returns the same-host pages it links to, as page
// stubs. It shows the member-listing pattern the URI driver relies on: every
// stub carries enough (an id and a URL) to be addressed and followed on its own.
func (c *Client) PageLinks(ctx context.Context, path string, limit int) ([]*Page, error) {
	path = strings.Trim(path, "/")
	body, err := c.Get(ctx, BaseURL+"/"+path)
	if err != nil {
		return nil, err
	}
	var out []*Page
	seen := map[string]bool{}
	for _, p := range linkPaths(body) {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, &Page{ID: p, URL: BaseURL + "/" + p})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

var (
	hrefRE = regexp.MustCompile(`href="(/[^":#?]+)"`)
	tagRE  = regexp.MustCompile(`<[^>]+>`)
)

// linkPaths pulls the relative link targets out of an HTML response, so a list
// op can turn each into an addressable page stub.
func linkPaths(body []byte) []string {
	var out []string
	for _, m := range hrefRE.FindAllSubmatch(body, -1) {
		if p := strings.Trim(string(m[1]), "/"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// pageText reduces an HTML response to a short plain-text preview, a stand-in
// for the typed extract a real endpoint would hand you.
func pageText(body []byte) string {
	s := strings.Join(strings.Fields(tagRE.ReplaceAllString(string(body), " ")), " ")
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}
