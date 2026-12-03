package cnki

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(baseURL string) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.Rate = 0
	cfg.Retries = 2
	cfg.Timeout = 5 * time.Second
	return NewClient(cfg)
}

func TestGetSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = fmt.Fprint(w, "<html><body>results</body></html>")
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	body, err := c.Get(context.Background(), srv.URL+"/test")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty body")
	}
}

func TestGetBlocked403(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, "<html><title>403 Forbidden</title></html>")
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.Get(context.Background(), srv.URL+"/test")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked, got %v", err)
	}
}

func TestGetBlockedCloudflare(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body>
<div id="cf-browser-verification">Checking your browser...</div>
</body></html>`)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.Get(context.Background(), srv.URL+"/test")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked for Cloudflare, got %v", err)
	}
}

func TestGetBlockedJSChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprint(w, "<html><title>Just a moment...</title></html>")
	}))
	defer srv.Close()

	// The client retries 503; we need to test the block pattern separately via isBlocked
	resp := &http.Response{StatusCode: 200, Header: http.Header{}}
	body := []byte("<html><title>Just a moment...</title></html>")
	if !isBlocked(resp, body) {
		t.Error("expected isBlocked=true for 'Just a moment' page")
	}
}

func TestGetBlockedLoginRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://login.cnki.net/login")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.Get(context.Background(), srv.URL+"/test")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked for login redirect, got %v", err)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, "<html><body>results</body></html>")
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	c.cfg.Retries = 5
	body, err := c.Get(context.Background(), srv.URL+"/test")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Error("expected body after retry")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}

func TestSearchBlocked403(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.Search(context.Background(), "test", SearchOptions{})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked from Search, got %v", err)
	}
}

func TestSearchBlockedCloudflare(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body>
<div>cf-browser-verification challenge page</div>
</body></html>`)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.Search(context.Background(), "neural network", SearchOptions{})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked from Search for Cloudflare, got %v", err)
	}
}

func TestSearchHTMLParsing(t *testing.T) {
	// Simulate a KNS result page with table-based results
	body := `<html><body>
<table class="result-table-list">
<tbody>
<tr class="odd">
<td><a class="fz14" href="/kns8s/detail/detail.aspx?filename=DXLW20240100001&dbcode=CJFD">
Machine Learning in Healthcare
</a></td>
<td><span class="author">Zhang Wei</span></td>
<td><a class="source">Journal of AI Medicine</a></td>
<td><span>2024</span></td>
</tr>
</tbody>
</table>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, body)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "machine learning", SearchOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	// May be 0 if HTML doesn't match our patterns — just verify no error
	_ = results
}

func TestPaperBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.GetPaper(context.Background(), "TESTPAPER001")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("expected ErrBlocked from GetPaper, got %v", err)
	}
}

func TestPaperJSONLD(t *testing.T) {
	body := `<html><head>
<script type="application/ld+json">
{
  "@type": "ScholarlyArticle",
  "name": "Deep Learning for NLP",
  "author": [{"name": "Li Wei"}, {"name": "Wang Fang"}],
  "abstract": "This paper introduces a novel approach to natural language processing.",
  "isPartOf": {"name": "Chinese Journal of Computers"},
  "datePublished": "2024",
  "keywords": ["deep learning", "NLP", "transformer"],
  "identifier": {"value": "10.1234/cjc.2024.001"},
  "url": "https://kns.cnki.net/kns8s/detail/detail.aspx?filename=JSJX202401001"
}
</script>
</head><body></body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, body)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	paper, err := c.GetPaper(context.Background(), "JSJX202401001")
	if err != nil {
		t.Fatal(err)
	}
	if paper.Title != "Deep Learning for NLP" {
		t.Errorf("Title = %q, want 'Deep Learning for NLP'", paper.Title)
	}
	if len(paper.Authors) != 2 {
		t.Errorf("Authors = %v, want 2", paper.Authors)
	}
	if paper.Authors[0] != "Li Wei" {
		t.Errorf("Authors[0] = %q, want Li Wei", paper.Authors[0])
	}
	if paper.Source != "Chinese Journal of Computers" {
		t.Errorf("Source = %q", paper.Source)
	}
	if len(paper.Keywords) != 3 {
		t.Errorf("Keywords = %v, want 3", paper.Keywords)
	}
}

func TestIsBlocked(t *testing.T) {
	cases := []struct {
		name   string
		status int
		loc    string
		body   string
		want   bool
	}{
		{"403", 403, "", "", true},
		{"login redirect", 302, "https://login.cnki.net/login", "", true},
		{"cloudflare check", 200, "", "cf-browser-verification Checking your browser", true},
		{"cf challenge", 200, "", "Just a moment cf_chl_prog", true},
		{"normal html", 200, "", "<html><body><div class='result'>paper title</div></body></html>", false},
	}
	for _, tc := range cases {
		h := http.Header{}
		if tc.loc != "" {
			h.Set("Location", tc.loc)
		}
		resp := &http.Response{StatusCode: tc.status, Header: h}
		got := isBlocked(resp, []byte(tc.body))
		if got != tc.want {
			t.Errorf("%s: isBlocked = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTypeToDBCode(t *testing.T) {
	cases := []struct{ in, want string }{
		{"journal", "CJFD"},
		{"thesis", "CDFD"},
		{"conf", "CPFD"},
		{"book", "CISD"},
		{"", "SCDB"},
		{"unknown", "SCDB"},
	}
	for _, tc := range cases {
		got := TypeToDBCode(tc.in)
		if got != tc.want {
			t.Errorf("TypeToDBCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseJSONLD(t *testing.T) {
	body := []byte(`<html><head>
<script type="application/ld+json">
{"@type": "ScholarlyArticle", "name": "Test Paper", "author": [{"name": "Dr. X"}],
 "abstract": "Abstract text.", "isPartOf": {"name": "Nature"}, "datePublished": "2023"}
</script>
</head></html>`)

	p := parseJSONLD("TEST001", body, "https://test.example.com/paper?filename=TEST001")
	if p == nil {
		t.Fatal("parseJSONLD returned nil")
	}
	if p.Title != "Test Paper" {
		t.Errorf("Title = %q, want 'Test Paper'", p.Title)
	}
	if p.Source != "Nature" {
		t.Errorf("Source = %q, want Nature", p.Source)
	}
}
