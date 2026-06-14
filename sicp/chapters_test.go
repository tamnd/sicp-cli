package sicp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/sicp-cli/sicp"
)

const fakeHTML = `<html><body>
<a href="Chapter-1.xhtml#Chapter-1" target="_parent">1 Building Abstractions with Procedures</a>
<a href="Chapter-2.xhtml#Chapter-2" target="_parent">2 Building Abstractions with Data</a>
</body></html>`

func newTestClient(ts *httptest.Server) *sicp.Client {
	c := sicp.NewClient()
	c.Rate = 0
	// Override HTTP client to talk to test server by rewriting URLs.
	// We set a custom transport that redirects all requests to ts.URL.
	c.HTTP = &http.Client{
		Transport: &testTransport{base: ts.URL, inner: http.DefaultTransport},
	}
	return c
}

type testTransport struct {
	base  string
	inner http.RoundTripper
}

func (t *testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Rewrite the host to the test server.
	u := *req.URL
	u.Scheme = "http"
	u.Host = req.URL.Host
	// Replace base host with test server host.
	newURL := t.base + req.URL.Path
	if req.URL.RawQuery != "" {
		newURL += "?" + req.URL.RawQuery
	}
	newReq, err := http.NewRequestWithContext(req.Context(), req.Method, newURL, req.Body)
	if err != nil {
		return nil, err
	}
	newReq.Header = req.Header
	return t.inner.RoundTrip(newReq)
}

func TestChapters(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, fakeHTML)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	chapters, err := c.Chapters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 {
		t.Fatalf("want 2, got %d", len(chapters))
	}
	if chapters[0].Number != 1 {
		t.Errorf("Number[0] = %d", chapters[0].Number)
	}
	if chapters[0].Title != "Building Abstractions with Procedures" {
		t.Errorf("Title[0] = %q", chapters[0].Title)
	}
	if chapters[0].Rank != 1 {
		t.Errorf("Rank = %d", chapters[0].Rank)
	}
}
