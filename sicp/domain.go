package sicp

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes sicp as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/sicp-cli/sicp"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// sicp:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone sicp binary (see cli.NewApp), so the
// binary and a host share one source of truth.
//
// This is the scaffold's starting point: one resource type, "page", served by a
// resolver op and a list op. Add your real types here as you model the site.
func init() { kit.Register(Domain{}) }

// Domain is the sicp driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "sicp",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "sicp",
			Short:  "Browse the SICP book from the command line",
			Long: `Browse Structure and Interpretation of Computer Programs (SICP) from the command line.

sicp reads public data from sarabander.github.io/sicp over plain HTTPS, shapes it
into clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: "sarabander.github.io/sicp",
			Repo: "https://github.com/tamnd/sicp-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// toc: table of contents (chapter/section list).
	kit.Handle(app, kit.OpMeta{Name: "toc", Group: "read", List: true,
		Summary: "List all chapters (table of contents)"}, listChapters)

	// chapters: alias for toc.
	kit.Handle(app, kit.OpMeta{Name: "chapters", Group: "read", List: true,
		Summary: "List all SICP chapters"}, listChapters)

	// read: content of a section (e.g. "1.1.1").
	kit.Handle(app, kit.OpMeta{Name: "read", Group: "read", Single: true,
		Summary: "Read a section by its number (e.g. 1.1.1)",
		Args:    []kit.Arg{{Name: "section", Help: "section number (e.g. 1.1.1)"}}}, readSection)

	// search: keyword search over ToC titles.
	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Search chapters by keyword",
		Args:    []kit.Arg{{Name: "query", Help: "search query"}}}, searchChapters)

	// info: site stats.
	kit.Handle(app, kit.OpMeta{Name: "info", Group: "read", Single: true,
		Summary: "Print site stats"}, getSiteInfo)

	// page: resolver op.
	kit.Handle(app, kit.OpMeta{Name: "page", Group: "read", Single: true,
		Summary: "Fetch a page by path or URL", URIType: "page", Resolver: true,
		Args: []kit.Arg{{Name: "ref", Help: "page path or URL"}}}, getPage)

	// links: list op.
	kit.Handle(app, kit.OpMeta{Name: "links", Group: "read", List: true,
		Summary: "List the pages a page links to", URIType: "page",
		Args: []kit.Arg{{Name: "ref", Help: "page path or URL"}}}, listLinks)
}

// newClient builds the client from the host-resolved config, so a host and the
// standalone binary pace and identify themselves the same way.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type chaptersIn struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type sectionIn struct {
	Section string  `kit:"arg" help:"section number (e.g. 1.1.1)"`
	Client  *Client `kit:"inject"`
}

type searchIn struct {
	Query  string  `kit:"arg" help:"search query"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type infoIn struct {
	Client *Client `kit:"inject"`
}

type pageRef struct {
	Ref    string  `kit:"arg" help:"page path or URL"`
	Client *Client `kit:"inject"`
}

type listRef struct {
	Ref    string  `kit:"arg" help:"page path or URL"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listChapters(ctx context.Context, in chaptersIn, emit func(*Chapter) error) error {
	chapters, err := in.Client.Chapters(ctx)
	if err != nil {
		return mapErr(err)
	}
	for i, ch := range chapters {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(ch); err != nil {
			return err
		}
	}
	return nil
}

func readSection(ctx context.Context, in sectionIn, emit func(*Section) error) error {
	sec, err := in.Client.ReadSection(ctx, in.Section)
	if err != nil {
		return mapErr(err)
	}
	return emit(sec)
}

func searchChapters(ctx context.Context, in searchIn, emit func(*SearchResult) error) error {
	results, err := in.Client.Search(ctx, in.Query)
	if err != nil {
		return mapErr(err)
	}
	for i, r := range results {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

func getSiteInfo(ctx context.Context, in infoIn, emit func(*Info) error) error {
	info, err := in.Client.SiteInfo(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(info)
}

func getPage(ctx context.Context, in pageRef, emit func(*Page) error) error {
	p, err := in.Client.GetPage(ctx, pagePath(in.Ref))
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func listLinks(ctx context.Context, in listRef, emit func(*Page) error) error {
	pages, err := in.Client.PageLinks(ctx, pagePath(in.Ref), in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, p := range pages {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: the URI-native string functions, pure and network-free ---

// Classify turns any accepted input — a bare path or a full sicp.com URL —
// into the canonical (type, id), so `ant resolve` and `ant url` touch no network.
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = pagePath(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized sicp reference: %q", input)
	}
	return "page", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "page" {
		return "", errs.Usage("sicp has no resource type %q", uriType)
	}
	return BaseURL + "/" + strings.Trim(id, "/"), nil
}

// --- helpers ---

// pagePath turns any accepted input into the canonical page id: the path of a
// full URL on this host, or a bare path with its slashes trimmed.
func pagePath(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return strings.Trim(u.Path, "/")
	}
	return strings.Trim(input, "/")
}

// mapErr converts a library error into the kit error kind that carries the right
// exit code, so a host renders the same outcomes the standalone binary does. As
// you add sentinel errors to the library, map them here, for example:
//
//	case errors.Is(err, ErrNotFound):
//		return errs.NotFound("%s", err.Error())
//	case errors.Is(err, ErrRateLimited):
//		return errs.RateLimited("%s", err.Error())
func mapErr(err error) error {
	return err
}
