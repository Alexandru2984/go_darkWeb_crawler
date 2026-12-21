package api

import (
	"bytes"
	"compress/zlib"
	"io"
	"net/http"
	"strings"
	"testing"
)

// pdfText inflates every content stream so assertions can see what was drawn.
func pdfText(t *testing.T, pdf []byte) []byte {
	t.Helper()
	var out []byte
	for rest := pdf; ; {
		start := bytes.Index(rest, []byte("stream\n"))
		if start < 0 {
			return out
		}
		rest = rest[start+len("stream\n"):]
		end := bytes.Index(rest, []byte("endstream"))
		if end < 0 {
			return out
		}
		if zr, err := zlib.NewReader(bytes.NewReader(rest[:end])); err == nil {
			plain, _ := io.ReadAll(zr)
			out = append(out, plain...)
		}
		rest = rest[end:]
	}
}

// Accented titles used to reach the PDF as raw UTF-8 bytes, which the cp1252
// core font printed as two garbage glyphs per character.
func TestExportPDFTranslatesUnicodeTitles(t *testing.T) {
	h, db := newAPI(t)
	uid, token := mkUser(t, db, "pdf-export@test.invalid", "user")
	const url = "http://" + apiTestOnionHost + "/"
	if _, err := db.Conn.Exec(`INSERT INTO nodes (url, host, title, processing_status, user_id)
		VALUES ($1, $2, 'Café Ünïcode', 'completed', $3)`, url, apiTestOnionHost, uid); err != nil {
		t.Fatalf("seed node: %v", err)
	}

	rr := do(t, h, http.MethodGet, "/api/export?format=pdf", token)
	if rr.Code != http.StatusOK {
		t.Fatalf("export status = %d: %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content type = %q", ct)
	}
	body := rr.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", body[:min(len(body), 16)])
	}
	// cp1252 é is 0xE9; the raw UTF-8 encoding would be C3 A9.
	text := pdfText(t, body)
	if !bytes.Contains(text, []byte("Caf\xe9 \xdcn\xefcode")) {
		t.Fatalf("translated title not found in page content (%d bytes inflated)", len(text))
	}
	if bytes.Contains(text, []byte("Caf\xc3\xa9")) {
		t.Fatal("title was written as raw UTF-8 bytes")
	}
}

func TestNodeLinksHideOtherTenants(t *testing.T) {
	h, db := newAPI(t)
	ownerID, ownerToken := mkUser(t, db, "links-api-owner@test.invalid", "user")
	_, otherToken := mkUser(t, db, "links-api-other@test.invalid", "user")
	url := "http://" + apiTestOnionHost + "/"
	if _, err := db.Conn.Exec(`INSERT INTO nodes (url, host, processing_status, user_id) VALUES ($1, $2, 'completed', $3)`,
		url, apiTestOnionHost, ownerID); err != nil {
		t.Fatal(err)
	}
	body := `{"url":"` + url + `"}`
	if rr := doWithBody(t, h, http.MethodPost, "/api/node/links", ownerToken, strings.NewReader(body)); rr.Code != http.StatusOK {
		t.Fatalf("owner = %d: %s", rr.Code, rr.Body.String())
	}
	if rr := doWithBody(t, h, http.MethodPost, "/api/node/links", otherToken, strings.NewReader(body)); rr.Code != http.StatusNotFound {
		t.Fatalf("other tenant = %d, want 404", rr.Code)
	}
	if rr := doWithBody(t, h, http.MethodPost, "/api/node/links", ownerToken, strings.NewReader(`{"url":"http://example.com/"}`)); rr.Code != http.StatusBadRequest {
		t.Fatalf("clearnet URL = %d, want 400", rr.Code)
	}
}
