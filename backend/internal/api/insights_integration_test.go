package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestInsightsAreAccountScoped(t *testing.T) {
	h, db := newAPI(t)
	ownerID, ownerToken := mkUser(t, db, "insights-api-owner@test.invalid", "user")
	otherID, _ := mkUser(t, db, "insights-api-other@test.invalid", "user")
	if _, err := db.Conn.Exec(`INSERT INTO nodes (url, host, title, status_code, processing_status, category, user_id) VALUES
		('http://mine.onion/', 'mine.onion', 'Mine', 200, 'completed', 'forum', $1),
		('http://theirs.onion/', 'theirs.onion', 'Theirs', 200, 'completed', 'market', $2)`, ownerID, otherID); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if rr := do(t, h, http.MethodGet, "/api/insights", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous insights = %d, want 401", rr.Code)
	}

	rr := do(t, h, http.MethodGet, "/api/insights", ownerToken)
	if rr.Code != http.StatusOK {
		t.Fatalf("insights = %d: %s", rr.Code, rr.Body.String())
	}
	if cc := rr.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	var body struct {
		Scope  string `json:"scope"`
		Totals struct {
			Nodes int `json:"nodes"`
		} `json:"totals"`
		Categories []struct {
			Key string `json:"key"`
		} `json:"categories"`
		Discoveries []json.RawMessage `json:"discoveries"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Scope != "account" || body.Totals.Nodes != 1 || len(body.Discoveries) != 30 {
		t.Fatalf("unexpected body: %s", rr.Body.String())
	}
	for _, c := range body.Categories {
		if c.Key == "market" {
			t.Fatal("another account's category leaked into insights")
		}
	}
}

func TestInsightsAreRateLimited(t *testing.T) {
	h, db := newAPI(t)
	_, token := mkUser(t, db, "insights-api-limit@test.invalid", "user")
	for i := 0; i < 20; i++ {
		if rr := do(t, h, http.MethodGet, "/api/insights", token); rr.Code != http.StatusOK {
			t.Fatalf("request %d = %d", i+1, rr.Code)
		}
	}
	if rr := do(t, h, http.MethodGet, "/api/insights", token); rr.Code != http.StatusTooManyRequests {
		t.Fatalf("21st request = %d, want 429", rr.Code)
	}
}
