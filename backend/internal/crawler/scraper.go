package crawler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"onion-spider/internal/onion"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/charset"
)

// ScrapeResult holds the cleaned data from an onion page
type ScrapeResult struct {
	Title        string
	Content      string
	FoundOnions  []string
	ServerHeader string
	StatusCode   int
	Metadata     string // JSON string
	Category     string // ex: "marketplace", "forum", "wiki", "unknown"
}

var spaceRegex = regexp.MustCompile(`\s+`)

// ScrapePage downloads and parses an HTML page, returning the title and found onion links.
// Accepts a context so it can be cancelled on shutdown.
func ScrapePage(ctx context.Context, client *http.Client, targetURL string) (*ScrapeResult, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; rv:109.0) Gecko/20100101 Firefox/115.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error executing request: %w", err)
	}
	defer resp.Body.Close()

	result := &ScrapeResult{
		StatusCode:   resp.StatusCode,
		ServerHeader: truncateRunes(cleanText(resp.Header.Get("Server")), maxServerHeaderRunes),
		FoundOnions:  []string{},
		Metadata:     "{}",
		Category:     "unknown",
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !strings.Contains(contentType, "text/html") &&
		!strings.Contains(contentType, "text/plain") && !strings.Contains(contentType, "xml") {
		return result, nil
	}

	// OOM protection: read at most 1MB (sufficient for any useful page)
	doc, err := goquery.NewDocumentFromReader(utf8Body(io.LimitReader(resp.Body, maxPageBytes), contentType))
	if err != nil {
		return result, nil
	}

	result.Title = truncateRunes(cleanText(strings.TrimSpace(doc.Find("title").Text())), maxTitleRunes)

	doc.Find("script, style, noscript, iframe").Remove()
	content := strings.TrimSpace(spaceRegex.ReplaceAllString(cleanText(doc.Find("body").Text()), " "))
	const maxContentBytes = 100 * 1024 // 100KB — prevents storing gigantic pages in the DB
	result.Content = truncateUTF8(content, maxContentBytes)

	metaData := make(map[string]any)
	doc.Find("meta").Each(func(i int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		content, _ := s.Attr("content")
		if name == "description" || name == "keywords" {
			metaData[name] = truncateUTF8(cleanText(strings.TrimSpace(content)), 1000)
		}
	})
	// Structured intelligence: crypto addresses, PGP keys and contact emails
	// found in the page text. Stored under metadata.entities so existing
	// consumers (which read description/keywords) keep working unchanged.
	if ents := ExtractEntities(result.Content); !ents.Empty() {
		metaData["entities"] = ents
	}
	if len(metaData) > 0 {
		if jsonBytes, err := json.Marshal(metaData); err == nil {
			result.Metadata = string(jsonBytes)
		}
	}

	// Resolve relative URLs against the current page and preserve the full path
	baseURL, _ := url.Parse(targetURL)

	// collectOnion resolves an href/src against baseURL, normalizes it and adds it if .onion
	collectOnion := func(href string) {
		// Case-insensitive scheme check: `JavaScript:` / `MAILTO:` / `\tjavascript:`
		// would slip past a naive HasPrefix on the raw href. Lowercase + trim
		// covers known dangerous schemes; the final http/https check below is
		// the load-bearing gate, this is defense-in-depth that also satisfies
		// CodeQL's "incomplete URL scheme check" query.
		lower := strings.ToLower(strings.TrimSpace(href))
		if lower == "" || lower == "#" ||
			strings.HasPrefix(lower, "javascript:") ||
			strings.HasPrefix(lower, "mailto:") ||
			strings.HasPrefix(lower, "data:") ||
			strings.HasPrefix(lower, "vbscript:") ||
			strings.HasPrefix(lower, "file:") {
			return
		}
		parsed, err := url.Parse(strings.TrimSpace(href))
		if err != nil {
			return
		}
		resolved := baseURL.ResolveReference(parsed)
		resolved.Fragment = "" // fragments (#section) don't change the page content
		resolved.Scheme = strings.ToLower(resolved.Scheme)
		resolved.Host = strings.ToLower(resolved.Host)
		if resolved.Path == "" {
			resolved.Path = "/"
		}
		if onion.IsV3URL(resolved.String()) {
			result.FoundOnions = append(result.FoundOnions, resolved.String())
		}
	}

	// <a href>
	doc.Find("a[href]").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		collectOnion(href)
	})

	// <area href> (image maps)
	doc.Find("area[href]").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		collectOnion(href)
	})

	// <link rel="canonical"> and other <link href>
	doc.Find("link[href]").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		collectOnion(href)
	})

	// <form action>
	doc.Find("form[action]").Each(func(i int, s *goquery.Selection) {
		action, _ := s.Attr("action")
		collectOnion(action)
	})

	// <meta http-equiv="refresh" content="5; url=...">
	doc.Find(`meta[http-equiv="refresh"], meta[http-equiv="Refresh"]`).Each(func(i int, s *goquery.Selection) {
		content, _ := s.Attr("content")
		// Format: "delay; url=..." or "delay; URL=..."
		lower := strings.ToLower(content)
		if idx := strings.Index(lower, "url="); idx != -1 {
			collectOnion(strings.TrimSpace(content[idx+4:]))
		}
	})
	result.FoundOnions = removeDuplicates(result.FoundOnions)
	// Limit the number of links per page to prevent flooding the queue
	const maxFoundOnions = 300
	if len(result.FoundOnions) > maxFoundOnions {
		result.FoundOnions = result.FoundOnions[:maxFoundOnions]
	}
	result.Category = Categorize(result.Title, result.Content)

	return result, nil
}

func removeDuplicates(elements []string) []string {
	seen := make(map[string]struct{}, len(elements))
	result := make([]string, 0, len(elements))
	for _, v := range elements {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			result = append(result, v)
		}
	}
	return result
}

// truncateUTF8 cuts a string to maxBytes bytes without breaking multi-byte UTF-8 sequences.
// Storage bounds. PostgreSQL enforces the two rune limits as column types
// (nodes.server_header is VARCHAR(100); production databases that predate the
// migrations also hold nodes.title as VARCHAR(255)), so a longer value would
// make the whole crawl result unstorable rather than merely truncated.
const (
	maxPageBytes         = 1 << 20
	maxTitleRunes        = 255
	maxServerHeaderRunes = 100
)

// utf8Body converts a response body to UTF-8 using the charset declared in the
// Content-Type header, a byte-order mark or a <meta charset> in the first
// kilobyte. Onion services still publish windows-1251, Shift_JIS, GB2312 and
// Latin-1 pages; read as UTF-8 their text is a byte sequence PostgreSQL refuses
// to store. An unknown label keeps the raw bytes, which cleanText then repairs.
func utf8Body(body io.Reader, contentType string) io.Reader {
	decoded, err := charset.NewReader(body, contentType)
	if err != nil {
		return body
	}
	return decoded
}

// cleanText makes scraped text storable: PostgreSQL text and jsonb reject NUL
// and invalid UTF-8, and either one used to fail the whole row.
func cleanText(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	return strings.ToValidUTF8(s, "\uFFFD")
}

// truncateUTF8 cuts s to at most maxBytes without splitting a multi-byte rune.
// It walks back from the cut to the first byte of the rune straddling it and
// drops that rune whole; a lead byte left on its own is invalid UTF-8.
func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	if maxBytes <= 0 {
		return ""
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// truncateRunes keeps at most maxRunes characters, the unit VARCHAR(n) counts.
func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}
