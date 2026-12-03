package cnki

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the CNKI kit driver.
type Domain struct{}

// Info describes the scheme and identity for the cnki driver.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "cnki",
		Hosts:  []string{Host, KNSHost, "www.cnki.net"},
		Identity: kit.Identity{
			Binary: "cnki",
			Short:  "Search CNKI academic papers",
			Long: `cnki reads public CNKI (中国知网) academic metadata over HTTPS.

NOTE: CNKI blocks datacenter IPs via Cloudflare WAF. Commands exit 5 when
the block fires. Run from a residential IP for best results.

Quick start:
  cnki search "machine learning"           search papers
  cnki search "neural network" --type journal  journal articles only
  cnki paper DXLW202401001                 paper metadata by ID`,
			Site: Host,
			Repo: "https://github.com/tamnd/cnki-cli",
		},
	}
}

// Register installs the client factory and the two operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "papers",
		Summary: "Search CNKI academic papers",
		Args:    []kit.Arg{{Name: "query", Help: "search keywords"}},
	}, searchOp)

	kit.Handle(app, kit.OpMeta{
		Name:     "paper",
		Group:    "papers",
		Single:   true,
		Resolver: true,
		URIType:  "paper",
		Summary:  "Fetch paper metadata by CNKI ID",
		Args:     []kit.Arg{{Name: "id", Help: "CNKI filename/ID"}},
	}, paperOp)
}

func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient(DefaultConfig())
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.cfg.Timeout = cfg.Timeout
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- input structs ---

type searchInput struct {
	Query  string  `kit:"arg" help:"search keywords"`
	Type   string  `kit:"flag" name:"type" help:"paper type: journal|thesis|conf|book"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Page   int     `kit:"flag" name:"page" help:"result page number"`
	Client *Client `kit:"inject"`
}

type paperInput struct {
	ID     string  `kit:"arg" help:"CNKI paper filename/ID"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func searchOp(ctx context.Context, in searchInput, emit func(*PaperResult) error) error {
	results, err := in.Client.Search(ctx, in.Query, SearchOptions{
		Type:  in.Type,
		Limit: in.Limit,
		Page:  in.Page,
	})
	if err != nil {
		return mapErr(err)
	}
	for i := range results {
		if err := emit(&results[i]); err != nil {
			return err
		}
	}
	return nil
}

func paperOp(ctx context.Context, in paperInput, emit func(*Paper) error) error {
	p, err := in.Client.GetPaper(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

// --- Resolver ---

var (
	filenameQueryRE = regexp.MustCompile(`(?i)[?&]filename=([^&"]+)`)
	knsIDRE         = regexp.MustCompile(`^[A-Z0-9_\-\.]+$`)
)

// Classify turns a CNKI paper URL or bare ID into (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if u, err2 := url.Parse(input); err2 == nil &&
		(u.Scheme == "http" || u.Scheme == "https") {
		if m := filenameQueryRE.FindStringSubmatch(input); m != nil {
			return "paper", m[1], nil
		}
	}
	if knsIDRE.MatchString(input) && len(input) > 3 {
		return "paper", input, nil
	}
	return "", "", errs.Usage("unrecognized CNKI reference: %q", input)
}

// Locate returns the canonical URL for (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "paper":
		return BaseURL + "/kns8s/detail/detail.aspx?filename=" + url.QueryEscape(id), nil
	}
	return "", errs.Usage("cnki has no resource type %q", uriType)
}

// mapErr converts library errors to kit error kinds.
func mapErr(err error) error {
	switch {
	case err == ErrBlocked:
		return errs.RateLimited("%s", err.Error())
	case err == ErrNotFound:
		return errs.NotFound("%s", err.Error())
	}
	return err
}
