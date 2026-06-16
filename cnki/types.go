package cnki

// PaperResult is one item from a CNKI search result page.
type PaperResult struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Authors  string `json:"authors"`
	Source   string `json:"source"`
	Year     string `json:"year"`
	DBCode   string `json:"db_code"`
	Abstract string `json:"abstract"`
	URL      string `json:"url"`
}

// Paper is the full metadata record for a single CNKI paper.
type Paper struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors"`
	Abstract string   `json:"abstract"`
	Source   string   `json:"source"`
	Year     string   `json:"year"`
	Volume   string   `json:"volume"`
	Issue    string   `json:"issue"`
	Pages    string   `json:"pages"`
	DOI      string   `json:"doi"`
	Keywords []string `json:"keywords"`
	DBCode   string   `json:"db_code"`
	URL      string   `json:"url"`
}
