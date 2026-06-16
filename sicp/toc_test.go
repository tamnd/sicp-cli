package sicp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/sicp-cli/sicp"
)

const fakeIndexHTML = `<html><body>
<a href="Chapter-1.xhtml#Chapter-1" target="_parent">1 Building Abstractions with Procedures</a>
<a href="Chapter-2.xhtml#Chapter-2" target="_parent">2 Building Abstractions with Data</a>
</body></html>`

const fakeChapterHTML = `<html><body>
<h2>1.1 The Elements of Programming</h2>
<h3>1.1.1 Expressions</h3>
<p>Typing an expression at the interpreter prompt...</p>
<h3>1.1.2 Naming and the Environment</h3>
<p>A critical aspect of a programming language...</p>
</body></html>`

func newSICPTestClient(mux map[string]string, ts *httptest.Server) *sicp.Client {
	c := sicp.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &sicp_testTransport{mux: mux, base: ts.URL, inner: http.DefaultTransport},
	}
	return c
}

type sicp_testTransport struct {
	mux   map[string]string
	base  string
	inner http.RoundTripper
}

func (t *sicp_testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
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

func TestReadSection(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "Chapter-1") {
			fmt.Fprint(w, fakeChapterHTML)
		} else {
			fmt.Fprint(w, fakeIndexHTML)
		}
	}))
	defer ts.Close()

	c := newSICPTestClient(nil, ts)
	sec, err := c.ReadSection(context.Background(), "1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if sec.ID != "1.1.1" {
		t.Errorf("ID = %q, want 1.1.1", sec.ID)
	}
	if sec.Title != "Expressions" {
		t.Errorf("Title = %q, want Expressions", sec.Title)
	}
	if sec.Body == "" {
		t.Error("Body should not be empty")
	}
}

func TestSearch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newSICPTestClient(nil, ts)
	results, err := c.Search(context.Background(), "abstractions")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
	if results[0].Rank != 1 {
		t.Errorf("Rank[0] = %d, want 1", results[0].Rank)
	}
	if results[0].Title != "Building Abstractions with Procedures" {
		t.Errorf("Title[0] = %q", results[0].Title)
	}
}

func TestSearchNoMatch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newSICPTestClient(nil, ts)
	results, err := c.Search(context.Background(), "xyznotfound")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestSiteInfo(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, fakeIndexHTML)
	}))
	defer ts.Close()

	c := newSICPTestClient(nil, ts)
	info, err := c.SiteInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Chapters != 2 {
		t.Errorf("Chapters = %d, want 2", info.Chapters)
	}
	if info.Site == "" {
		t.Error("Site should not be empty")
	}
}
