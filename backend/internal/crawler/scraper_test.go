package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestScrapePage(t *testing.T) {
	// Create a test HTTP server that emulates an onion site
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Server", "TestServer/1.0")
		w.WriteHeader(200)
		w.Write([]byte(`
			<html>
			<head>
				<title>The Hidden Test Wiki</title>
				<meta name="description" content="A test page for the crawler">
				<meta name="keywords" content="test, crawler, spider">
			</head>
			<body>
				<h1>Welcome to the Hidden Wiki</h1>
				<p>This is a paragraph with <strong>important content</strong>.</p>
				
				<script>
					// The crawler should not extract this text
					console.log("Secret hacker code");
				</script>
				
				<style>
					body { color: black; }
				</style>
				
				<ul>
					<li><a href="http://` + testOnionHostA + `/search?q=test">DuckDuckGo</a></li>
					<li><a href="/local-page">Local Page (Should be ignored)</a></li>
				</ul>
			</body>
			</html>
		`))
	}))
	defer server.Close()

	client := server.Client()

	result, err := ScrapePage(context.Background(), client, server.URL)
	if err != nil {
		t.Fatalf("Unexpected error running scraper: %v", err)
	}

	// 1. Check the Title
	if result.Title != "The Hidden Test Wiki" {
		t.Errorf("Incorrect title. Expected 'The Hidden Test Wiki', got '%s'", result.Title)
	}

	// 2. Check Server Header
	if result.ServerHeader != "TestServer/1.0" {
		t.Errorf("Incorrect Server Header. Expected 'TestServer/1.0', got '%s'", result.ServerHeader)
	}

	// 3. Check Content Extraction (clean text)
	expectedContent := "Welcome to the Hidden Wiki This is a paragraph with important content. DuckDuckGo Local Page (Should be ignored)"
	if result.Content != expectedContent {
		t.Errorf("Incorrect extracted content.\nExpected: '%s'\nGot: '%s'", expectedContent, result.Content)
	}

	// 4. Check Onion Link Extraction (with full path)
	if len(result.FoundOnions) != 1 {
		t.Fatalf("Expected 1 onion link, got %d: %v", len(result.FoundOnions), result.FoundOnions)
	}

	// The full URL with path must be preserved (fix #5)
	expectedOnion := "http://" + testOnionHostA + "/search?q=test"
	if result.FoundOnions[0] != expectedOnion {
		t.Errorf("Incorrect extracted onion link. Expected '%s', got '%s'", expectedOnion, result.FoundOnions[0])
	}
}

func TestScrapePageExtraLinkSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head>
			<link rel="canonical" href="http://%s/canon">
			<meta http-equiv="refresh" content="5; url=http://%s/redir">
		</head><body>
			<form action="http://%s/submit">
				<input type="submit">
			</form>
			<map><area href="http://%s/area"></map>
		</body></html>`, testOnionHostA, testOnionHostB, testOnionHostC, testOnionHostD)
	}))
	defer server.Close()

	result, err := ScrapePage(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	wantURLs := []string{
		"http://" + testOnionHostA + "/canon",
		"http://" + testOnionHostB + "/redir",
		"http://" + testOnionHostC + "/submit",
		"http://" + testOnionHostD + "/area",
	}

	found := make(map[string]bool)
	for _, u := range result.FoundOnions {
		found[u] = true
	}
	for _, want := range wantURLs {
		if !found[want] {
			t.Errorf("Expected URL was not extracted: %s\nFound: %v", want, result.FoundOnions)
		}
	}
}

func TestScrapePageContentTruncation(t *testing.T) {
	// Page with content larger than the 100KB limit
	bigContent := strings.Repeat("a", 200*1024)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head><title>Big Page</title></head><body>%s</body></html>`, bigContent)
	}))
	defer server.Close()

	result, err := ScrapePage(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	const maxBytes = 100 * 1024
	if len(result.Content) > maxBytes {
		t.Errorf("Content not truncated: %d bytes, max %d bytes", len(result.Content), maxBytes)
	}
}

func TestScrapePageNonHTMLSkipped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte{0x00, 0x01, 0x02, 0x03})
	}))
	defer server.Close()

	result, err := ScrapePage(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if result.Content != "" {
		t.Errorf("Content extracted from a binary file — expected empty, got: %q", result.Content)
	}
}

// Onion services still publish legacy encodings. Read as UTF-8 their bytes are
// invalid, and PostgreSQL used to reject the whole crawl result as a storage
// failure; the page was then parked as failed for thirty days.
func TestScrapePageDecodesDeclaredCharset(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		wantTitle   string
		wantContent string
	}{
		{
			name:        "header charset",
			contentType: "text/html; charset=windows-1251",
			body:        "<html><head><title>\xcf\xf0\xe8\xe2\xe5\xf2</title></head><body>\xcc\xe8\xf0</body></html>",
			wantTitle:   "Привет",
			wantContent: "Мир",
		},
		{
			name:        "meta charset",
			contentType: "text/html",
			body:        `<html><head><meta charset="iso-8859-1"><title>caf` + "\xe9" + `</title></head><body>na` + "\xefve" + `</body></html>`,
			wantTitle:   "café",
			wantContent: "naïve",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()

			result, err := ScrapePage(context.Background(), server.Client(), server.URL)
			if err != nil {
				t.Fatalf("ScrapePage: %v", err)
			}
			if result.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", result.Title, tc.wantTitle)
			}
			if result.Content != tc.wantContent {
				t.Errorf("content = %q, want %q", result.Content, tc.wantContent)
			}
		})
	}
}

// Invalid bytes and NUL survive charset decoding when a page lies about its
// encoding. Both are rejected by PostgreSQL text and jsonb columns.
func TestScrapePageProducesStorableText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Server", "nginx\xff")
		w.Write([]byte("<html><head><title>bad\xff\x00title</title>" +
			`<meta name="description" content="desc` + "\x00\xfe" + `"></head>` +
			"<body>body\xc3\x00text</body></html>"))
	}))
	defer server.Close()

	result, err := ScrapePage(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("ScrapePage: %v", err)
	}
	for field, value := range map[string]string{
		"title":    result.Title,
		"content":  result.Content,
		"server":   result.ServerHeader,
		"metadata": result.Metadata,
	} {
		if !utf8.ValidString(value) {
			t.Errorf("%s is not valid UTF-8: %q", field, value)
		}
		if strings.ContainsRune(value, 0) || strings.Contains(value, `\u0000`) {
			t.Errorf("%s still carries NUL: %q", field, value)
		}
	}
	if !strings.HasPrefix(result.Title, "bad") || !strings.HasSuffix(result.Title, "title") {
		t.Errorf("title lost its readable text: %q", result.Title)
	}
}

func TestScrapePageCapsTitleToColumnWidth(t *testing.T) {
	long := strings.Repeat("ж", 400)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<html><head><title>" + long + "</title></head><body>x</body></html>"))
	}))
	defer server.Close()

	result, err := ScrapePage(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("ScrapePage: %v", err)
	}
	if got := utf8.RuneCountInString(result.Title); got != maxTitleRunes {
		t.Fatalf("title has %d runes, want %d", got, maxTitleRunes)
	}
}

func TestTruncateUTF8NeverSplitsARune(t *testing.T) {
	for _, s := range []string{"aé", "ab€", "a😀b", "€€€", "plain ascii", "ж😀é€"} {
		for limit := 0; limit <= len(s)+1; limit++ {
			got := truncateUTF8(s, limit)
			if !utf8.ValidString(got) {
				t.Fatalf("truncateUTF8(%q, %d) = %q is invalid UTF-8", s, limit, got)
			}
			if len(got) > limit || !strings.HasPrefix(s, got) {
				t.Fatalf("truncateUTF8(%q, %d) = %q is not a bounded prefix", s, limit, got)
			}
			// Only a straddling rune may be dropped, never a whole extra one.
			if limit < len(s) && len(got) < limit-3 {
				t.Fatalf("truncateUTF8(%q, %d) = %q dropped more than one rune", s, limit, got)
			}
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := truncateRunes("ж😀é€", 2); got != "ж😀" {
		t.Fatalf("truncateRunes = %q", got)
	}
	if got := truncateRunes("abc", 5); got != "abc" {
		t.Fatalf("truncateRunes short input = %q", got)
	}
}
