package cnki

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// SearchOptions controls a Search call.
type SearchOptions struct {
	Type  string // journal|thesis|conf|book|""
	Limit int
	Page  int
}

// TypeToDBCode converts a --type flag value to a CNKI dbcode parameter.
func TypeToDBCode(t string) string {
	switch t {
	case "journal":
		return "CJFD"
	case "thesis":
		return "CDFD"
	case "conf":
		return "CPFD"
	case "book":
		return "CISD"
	default:
		return "SCDB"
	}
}

// Search searches CNKI for papers matching query.
// Returns ErrBlocked (exit 5) from datacenter IPs blocked by Cloudflare.
func (c *Client) Search(ctx context.Context, query string, opts SearchOptions) ([]PaperResult, error) {
	if opts.Limit <= 0 {
		opts.Limit = 20
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	base := c.cfg.BaseURL
	if base == "" {
		base = BaseURL
	}
	dbcode := TypeToDBCode(opts.Type)
	u := fmt.Sprintf("%s/kns8s/defaultresult/index?dbcode=%s&kw=%s&korder=SU&page=%d",
		base, dbcode, url.QueryEscape(query), opts.Page)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	results := parseSearchHTML(body, dbcode, base)
	if opts.Limit > 0 && len(results) > opts.Limit {
		results = results[:opts.Limit]
	}
	return results, nil
}

var (
	// resultItemRE matches result card containers in the KNS HTML.
	resultItemRE = regexp.MustCompile(`(?s)<tr[^>]*class="[^"]*(?:odd|even)[^"]*"[^>]*>(.*?)</tr>`)

	// paperTitleRE extracts the paper title from an anchor.
	paperTitleRE = regexp.MustCompile(`(?s)<a[^>]*class="[^"]*fz14[^"]*"[^>]*>([^<]+)</a>`)

	// paperLinkRE extracts the detail URL.
	paperLinkRE = regexp.MustCompile(`href="(/kns8s/detail[^"]+)"`)

	// filenameRE extracts the filename/id from a detail URL.
	filenameRE = regexp.MustCompile(`filename=([^&"]+)`)

	// authorsRE extracts author list text.
	authorsRE = regexp.MustCompile(`(?s)class="[^"]*author[^"]*"[^>]*>([^<]+(?:<[^>]+>[^<]*</[^>]+>[^<]*)*)</`)

	// sourceRE extracts journal/conference source.
	sourceRE = regexp.MustCompile(`(?s)class="[^"]*source[^"]*"[^>]*>\s*<[^>]+>([^<]+)</`)

	// yearExtractRE extracts year from result card metadata.
	yearExtractRE = regexp.MustCompile(`\b(20\d{2}|19\d{2})\b`)

	// abstractRE extracts the snippet text.
	abstractRE = regexp.MustCompile(`(?s)class="[^"]*abstract[^"]*"[^>]*>([^<]+(?:<[^>]+>[^<]*</[^>]+>[^<]*)*)</`)

	// tagStripRE strips HTML tags for clean text.
	tagStripRE = regexp.MustCompile(`<[^>]+>`)
)

func parseSearchHTML(body []byte, dbcode, baseURL string) []PaperResult {
	if baseURL == "" {
		baseURL = BaseURL
	}
	s := string(body)
	var out []PaperResult

	for _, m := range resultItemRE.FindAllStringSubmatch(s, -1) {
		card := m[1]
		r := extractPaperResult(card, dbcode, baseURL)
		if r.Title != "" || r.ID != "" {
			out = append(out, r)
		}
	}

	// Newer layout: div-based cards
	if len(out) == 0 {
		out = parseDivCards(s, dbcode, baseURL)
	}

	return out
}

var divCardRE = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*result-item[^"]*"[^>]*>(.*?)</div>\s*</div>`)

func parseDivCards(s, dbcode, baseURL string) []PaperResult {
	var out []PaperResult
	for _, m := range divCardRE.FindAllStringSubmatch(s, -1) {
		r := extractPaperResult(m[1], dbcode, baseURL)
		if r.Title != "" || r.ID != "" {
			out = append(out, r)
		}
	}
	return out
}

func extractPaperResult(card, dbcode, baseURL string) PaperResult {
	r := PaperResult{DBCode: dbcode}

	if m := paperTitleRE.FindStringSubmatch(card); m != nil {
		r.Title = strings.TrimSpace(tagStripRE.ReplaceAllString(m[1], ""))
	}
	if m := paperLinkRE.FindStringSubmatch(card); m != nil {
		r.URL = baseURL + m[1]
		if fn := filenameRE.FindStringSubmatch(m[1]); fn != nil {
			r.ID = fn[1]
		}
	}
	if m := authorsRE.FindStringSubmatch(card); m != nil {
		r.Authors = strings.TrimSpace(tagStripRE.ReplaceAllString(m[1], ""))
	}
	if m := sourceRE.FindStringSubmatch(card); m != nil {
		r.Source = strings.TrimSpace(m[1])
	}
	if m := yearExtractRE.FindStringSubmatch(card); m != nil {
		r.Year = m[1]
	}
	if m := abstractRE.FindStringSubmatch(card); m != nil {
		r.Abstract = strings.TrimSpace(tagStripRE.ReplaceAllString(m[1], ""))
		if len(r.Abstract) > 200 {
			r.Abstract = r.Abstract[:197] + "..."
		}
	}
	return r
}
