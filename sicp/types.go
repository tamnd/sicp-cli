package sicp

// Chapter is one chapter of SICP.
type Chapter struct {
	Rank   int    `json:"rank"   csv:"rank"   tsv:"rank"`
	Number int    `json:"number" csv:"number" tsv:"number"`
	Title  string `json:"title"  csv:"title"  tsv:"title"`
	URL    string `json:"url"    csv:"url"    tsv:"url"`
}

// Section is one section of SICP (e.g. "1.1.1").
type Section struct {
	ID    string `json:"id"    csv:"id"    tsv:"id"`
	Title string `json:"title" csv:"title" tsv:"title"`
	URL   string `json:"url"   csv:"url"   tsv:"url"`
	Body  string `json:"body"  csv:"body"  tsv:"body"`
}

// SearchResult is one hit from a client-side ToC search.
type SearchResult struct {
	Rank  int    `json:"rank"  csv:"rank"  tsv:"rank"`
	ID    string `json:"id"    csv:"id"    tsv:"id"`
	Title string `json:"title" csv:"title" tsv:"title"`
	URL   string `json:"url"   csv:"url"   tsv:"url"`
}

// Info is site-level stats.
type Info struct {
	Site     string `json:"site"     csv:"site"     tsv:"site"`
	Chapters int    `json:"chapters" csv:"chapters" tsv:"chapters"`
	Source   string `json:"source"   csv:"source"   tsv:"source"`
}
