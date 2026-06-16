package cnki

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// GetPaper fetches a single paper by its CNKI filename/ID.
// Returns ErrBlocked (exit 5) from datacenter IPs.
func (c *Client) GetPaper(ctx context.Context, id string) (*Paper, error) {
	base := c.cfg.BaseURL
	if base == "" {
		base = BaseURL
	}
	u := fmt.Sprintf("%s/kns8s/detail/detail.aspx?filename=%s", base, url.QueryEscape(id))
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	return parsePaper(id, body, base), nil
}

// JSON-LD schema type for scholarly articles.
type jsonLDArticle struct {
	Type     string   `json:"@type"`
	Name     string   `json:"name"`
	Author   []struct {
		Name string `json:"name"`
	} `json:"author"`
	Abstract     string `json:"abstract"`
	IsPartOf     struct {
		Name string `json:"name"`
	} `json:"isPartOf"`
	DatePublished string   `json:"datePublished"`
	Keywords      []string `json:"keywords"`
	Identifier    struct {
		Value string `json:"value"`
	} `json:"identifier"`
	URL string `json:"url"`
}

var (
	jsonLDRE   = regexp.MustCompile(`(?s)<script[^>]+type="application/ld\+json"[^>]*>(.*?)</script>`)
	titleRE    = regexp.MustCompile(`(?s)<(?:div|h1)[^>]*id="chTitle"[^>]*>([^<]+)</`)
	authTagRE  = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*wxInfo[^"]*"[^>]*>(.*?)</div>`)
	absRE      = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*abstract-text[^"]*"[^>]*>(.*?)</div>`)
	sourceRE2  = regexp.MustCompile(`(?s)<div[^>]*id="online_source"[^>]*>(.*?)</div>`)
	kwdRE      = regexp.MustCompile(`(?s)class="[^"]*keyword[^"]*"[^>]*><a[^>]*>([^<]+)</a>`)
	doiRE      = regexp.MustCompile(`DOI[:\s]+([^\s<"]+)`)
	volRE      = regexp.MustCompile(`(?i)\bvol(?:ume)?\.?\s*(\d+)`)
	issueRE    = regexp.MustCompile(`(?i)\b(?:no|issue|iss)\.?\s*(\d+)`)
	pagesRE    = regexp.MustCompile(`(?i)\bpp?\.?\s*(\d+\s*[-–]\s*\d+)`)
	tagStripRE2 = regexp.MustCompile(`<[^>]+>`)
)

func parsePaper(id string, body []byte, baseURL string) *Paper {
	if baseURL == "" {
		baseURL = BaseURL
	}
	paperURL := fmt.Sprintf("%s/kns8s/detail/detail.aspx?filename=%s", baseURL, id)

	// Try JSON-LD first
	if p := parseJSONLD(id, body, paperURL); p != nil {
		return p
	}

	// HTML fallback
	return parsePaperHTML(id, body, paperURL)
}

func parseJSONLD(id string, body []byte, paperURL string) *Paper {
	for _, m := range jsonLDRE.FindAllSubmatch(body, -1) {
		var article jsonLDArticle
		if err := json.Unmarshal(m[1], &article); err != nil {
			continue
		}
		if article.Type != "ScholarlyArticle" && article.Type != "Article" {
			continue
		}
		p := &Paper{
			ID:       id,
			Title:    article.Name,
			Abstract: article.Abstract,
			Source:   article.IsPartOf.Name,
			Year:     article.DatePublished,
			DOI:      article.Identifier.Value,
			URL:      paperURL,
		}
		for _, a := range article.Author {
			if a.Name != "" {
				p.Authors = append(p.Authors, a.Name)
			}
		}
		p.Keywords = article.Keywords
		return p
	}
	return nil
}

func parsePaperHTML(id string, body []byte, paperURL string) *Paper {
	s := string(body)
	p := &Paper{ID: id, URL: paperURL}

	if m := titleRE.FindStringSubmatch(s); m != nil {
		p.Title = strings.TrimSpace(m[1])
	}
	if m := absRE.FindStringSubmatch(s); m != nil {
		p.Abstract = strings.TrimSpace(tagStripRE2.ReplaceAllString(m[1], ""))
	}
	if m := sourceRE2.FindStringSubmatch(s); m != nil {
		p.Source = strings.TrimSpace(tagStripRE2.ReplaceAllString(m[1], ""))
	}
	for _, m := range kwdRE.FindAllStringSubmatch(s, -1) {
		kw := strings.TrimSpace(m[1])
		if kw != "" {
			p.Keywords = append(p.Keywords, kw)
		}
	}
	if m := doiRE.FindStringSubmatch(s); m != nil {
		p.DOI = strings.TrimSpace(m[1])
	}
	if m := volRE.FindStringSubmatch(s); m != nil {
		p.Volume = m[1]
	}
	if m := issueRE.FindStringSubmatch(s); m != nil {
		p.Issue = m[1]
	}
	if m := pagesRE.FindStringSubmatch(s); m != nil {
		p.Pages = m[1]
	}
	if m := doiRE.FindStringSubmatch(s); m != nil {
		if yr := yearRE.FindStringSubmatch(m[1]); yr != nil {
			p.Year = yr[1]
		}
	}
	// Try to extract year from the source or metadata line
	if p.Year == "" {
		if m := yearRE.FindStringSubmatch(s); m != nil {
			p.Year = m[1]
		}
	}
	return p
}

var yearRE = regexp.MustCompile(`\b(20\d{2}|19\d{2})\b`)
