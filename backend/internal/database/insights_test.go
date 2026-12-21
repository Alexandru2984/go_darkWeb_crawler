package database

import (
	"context"
	"testing"
)

func TestInsightsAggregateOneTenant(t *testing.T) {
	db := newTestDB(t)
	owner := mustUser(t, db, "insights-owner@test.invalid")
	other := mustUser(t, db, "insights-other@test.invalid")

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Conn.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	// owner: three sites, one reachable forum, one 404 wiki, one network failure
	exec(`INSERT INTO nodes (url, host, title, status_code, server_header, processing_status, category, last_failure_code, last_crawled_at, discovered_at, user_id) VALUES
		('http://hub.onion/', 'hub.onion', 'Hub Root', 200, 'nginx/1.25.3 (Ubuntu)', 'completed', 'forum', '', CURRENT_TIMESTAMP - INTERVAL '2 hours', CURRENT_TIMESTAMP, $1),
		('http://hub.onion/about', 'hub.onion', 'About', 404, 'NGINX', 'completed', 'wiki', 'http_error', CURRENT_TIMESTAMP - INTERVAL '3 days', CURRENT_TIMESTAMP - INTERVAL '2 days', $1),
		('http://a.onion/', 'a.onion', '', 0, '', 'failed', 'unknown', 'network', NULL, CURRENT_TIMESTAMP - INTERVAL '40 days', $1),
		('http://b.onion/', 'b.onion', '', 0, 'Apache', 'pending', 'unknown', '', CURRENT_TIMESTAMP - INTERVAL '45 days', CURRENT_TIMESTAMP, $1)`, owner)
	// Two other sites link to the hub, and the hub links to itself.
	exec(`INSERT INTO edges (source_url, target_url, user_id) VALUES
		('http://a.onion/', 'http://hub.onion/', $1),
		('http://b.onion/', 'http://hub.onion/about', $1),
		('http://hub.onion/', 'http://hub.onion/about', $1),
		('http://hub.onion/', 'http://a.onion/', $1)`, owner)
	// other tenant: must never show up in the owner's figures
	exec(`INSERT INTO nodes (url, host, title, status_code, server_header, processing_status, category, user_id) VALUES
		('http://secret.onion/', 'secret.onion', 'Secret', 200, 'lighttpd', 'completed', 'market', $1),
		('http://x.onion/', 'x.onion', '', 0, '', 'pending', 'unknown', $1),
		('http://y.onion/', 'y.onion', '', 0, '', 'pending', 'unknown', $1),
		('http://z.onion/', 'z.onion', '', 0, '', 'pending', 'unknown', $1)`, other)
	exec(`INSERT INTO edges (source_url, target_url, user_id) VALUES
		('http://x.onion/', 'http://secret.onion/', $1), ('http://y.onion/', 'http://secret.onion/', $1),
		('http://z.onion/', 'http://secret.onion/', $1)`, other)

	got, err := db.GetInsights(context.Background(), owner, false)
	if err != nil {
		t.Fatalf("GetInsights: %v", err)
	}
	if got.Totals.Nodes != 4 || got.Totals.Hosts != 3 || got.Totals.Edges != 4 {
		t.Errorf("totals = %+v", got.Totals)
	}
	// Reachable counts completed pages that answered 2xx/3xx; attempts include failures.
	if got.Totals.Reachable != 1 || got.Totals.Attempted != 3 {
		t.Errorf("reachability = %d of %d, want 1 of 3", got.Totals.Reachable, got.Totals.Attempted)
	}
	want := map[string]int{"completed": 2, "pending": 1, "failed": 1, "crawling": 0, "blocked": 0, "cancelled": 0}
	if len(got.Statuses) != 6 || got.Statuses[0].Key != "completed" {
		t.Fatalf("statuses must keep their fixed order: %+v", got.Statuses)
	}
	for _, s := range got.Statuses {
		if s.Count != want[s.Key] {
			t.Errorf("status %s = %d, want %d", s.Key, s.Count, want[s.Key])
		}
	}
	counts := func(list []InsightCount) map[string]int {
		m := map[string]int{}
		for _, c := range list {
			m[c.Key] = c.Count
		}
		return m
	}
	if c := counts(got.HTTPClasses); c["2xx"] != 1 || c["4xx"] != 1 || c["no_response"] != 1 {
		t.Errorf("http classes = %+v", got.HTTPClasses)
	}
	if c := counts(got.Categories); c["forum"] != 1 || c["wiki"] != 1 || c["market"] != 0 || len(c) != 2 {
		t.Errorf("categories (completed only, own tenant) = %+v", got.Categories)
	}
	if c := counts(got.Failures); c["network"] != 1 || len(c) != 1 {
		t.Errorf("failures = %+v", got.Failures)
	}
	if c := counts(got.Freshness); c["day"] != 1 || c["week"] != 1 || c["older"] != 1 || c["never"] != 1 {
		t.Errorf("freshness = %+v", got.Freshness)
	}
	if c := counts(got.Servers); c["nginx"] != 2 || c["apache"] != 1 || c["lighttpd"] != 0 {
		t.Errorf("servers = %+v", got.Servers)
	}
	if len(got.Hubs) != 2 || got.Hubs[0].Host != "hub.onion" || got.Hubs[0].Inbound != 2 {
		t.Fatalf("hubs = %+v", got.Hubs)
	}
	if got.Hubs[0].URL != "http://hub.onion/" || got.Hubs[0].Title != "Hub Root" {
		t.Errorf("hub should resolve to its root page: %+v", got.Hubs[0])
	}
	if len(got.Discoveries) != insightDiscoveryDays {
		t.Fatalf("discoveries has %d days, want %d", len(got.Discoveries), insightDiscoveryDays)
	}
	// The database decides what "today" is; the test host may sit in another zone.
	var today string
	if err := db.Conn.QueryRow(`SELECT to_char(CURRENT_DATE, 'YYYY-MM-DD')`).Scan(&today); err != nil {
		t.Fatal(err)
	}
	if last := got.Discoveries[len(got.Discoveries)-1]; last.Date != today || last.Count != 2 {
		t.Errorf("today = %+v, want 2 discoveries", last)
	}

	global, err := db.GetInsights(context.Background(), owner, true)
	if err != nil {
		t.Fatalf("GetInsights(global): %v", err)
	}
	if global.Totals.Nodes != 8 || global.Hubs[0].Host != "secret.onion" {
		t.Errorf("global view = totals %+v hubs %+v", global.Totals, global.Hubs)
	}
}

func TestInsightsOnEmptyGraph(t *testing.T) {
	db := newTestDB(t)
	uid := mustUser(t, db, "insights-empty@test.invalid")
	got, err := db.GetInsights(context.Background(), uid, false)
	if err != nil {
		t.Fatalf("GetInsights: %v", err)
	}
	if got.Totals.Nodes != 0 || got.Hubs == nil || got.Categories == nil || got.Servers == nil || got.Failures == nil {
		t.Fatalf("empty graph must produce empty lists, not nulls: %+v", got)
	}
	for _, day := range got.Discoveries {
		if day.Count != 0 {
			t.Fatalf("unexpected discovery: %+v", day)
		}
	}
}
