// Package cnki is the library behind the cnki command line:
// the HTTP client, pacing, Cloudflare-detection, and typed data models for
// CNKI (中国知网 / cnki.net), China's largest academic database.
//
// CNKI deploys Cloudflare WAF + Alibaba Cloud CDN. Datacenter IPs receive
// 403 responses or Cloudflare JS challenge pages. The client detects these
// patterns and returns ErrBlocked, mapped to exit code 5 by the CLI.
package cnki

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent mimics a browser to reduce bot-detection friction.
const DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// Host is the primary CNKI hostname.
const Host = "cnki.net"

// KNSHost is the Knowledge Network Service search hostname.
const KNSHost = "kns.cnki.net"

// BaseURL is the KNS search endpoint root.
const BaseURL = "https://" + KNSHost

// ErrBlocked is returned when Cloudflare WAF or login gate blocks access.
// The CLI maps this to exit code 5 (KindRateLimited).
var ErrBlocked = errors.New("blocked by Cloudflare WAF or login gate (exit 5)")

// ErrNotFound is returned when a paper does not exist.
var ErrNotFound = errors.New("paper not found")

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults for kns.cnki.net.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      600 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client is a rate-limited, block-detecting HTTP client for CNKI.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				loc := req.URL.String()
				if strings.Contains(loc, "login.cnki.net") {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

// Get fetches rawURL and returns the body. Paces, retries, detects Cloudflare blocks.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	return c.do(ctx, rawURL)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		c.pace()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.cfg.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
		req.Header.Set("Referer", "https://www.cnki.net/")

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, rerr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if isBlocked(resp, body) {
			return nil, ErrBlocked
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("http %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, ErrNotFound
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("http %d", resp.StatusCode)
		}
		return body, nil
	}
	return nil, fmt.Errorf("after %d attempts: %w", c.cfg.Retries, lastErr)
}

// pace blocks until at least Rate has elapsed since the last request.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// isBlocked detects Cloudflare WAF blocks and CNKI login redirects.
func isBlocked(resp *http.Response, body []byte) bool {
	if resp.StatusCode == http.StatusForbidden {
		return true
	}
	if resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusMovedPermanently {
		loc := resp.Header.Get("Location")
		if strings.Contains(loc, "login.cnki.net") {
			return true
		}
	}
	s := string(body)
	return strings.Contains(s, "cf-browser-verification") ||
		strings.Contains(s, "Checking your browser") ||
		strings.Contains(s, "cf_chl_prog") ||
		strings.Contains(s, "Just a moment") ||
		strings.Contains(s, "cloudflare") && strings.Contains(s, "challenge")
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
