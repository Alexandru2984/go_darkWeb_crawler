package database

import (
	"context"
	"fmt"
	"testing"
)

func TestNodeLinksAreTenantScopedAndBounded(t *testing.T) {
	db := newTestDB(t)
	owner := mustUser(t, db, "links-owner@test.invalid")
	other := mustUser(t, db, "links-other@test.invalid")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Conn.Exec(query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	const hub = "http://hub.onion/"
	exec(`INSERT INTO nodes (url, host, title, processing_status, user_id) VALUES
		($1, 'hub.onion', 'Hub', 'completed', $2),
		('http://in.onion/', 'in.onion', 'Inbound page', 'completed', $2),
		('http://out.onion/', 'out.onion', '', 'pending', $2)`, hub, owner)
	exec(`INSERT INTO edges (source_url, target_url, user_id) VALUES
		('http://in.onion/', $1, $2), ($1, 'http://out.onion/', $2), ($1, $1, $2)`, hub, owner)
	// The other account crawled the same hub and titled a neighbour itself.
	exec(`INSERT INTO nodes (url, host, title, processing_status, user_id) VALUES
		($1, 'hub.onion', 'Their hub', 'completed', $2),
		('http://spy.onion/', 'spy.onion', 'Spy', 'completed', $2),
		('http://out.onion/', 'out.onion', 'Their title for out', 'completed', $2)`, hub, other)
	exec(`INSERT INTO edges (source_url, target_url, user_id) VALUES
		('http://spy.onion/', $1, $2), ($1, 'http://out.onion/', $2)`, hub, other)

	got, err := db.GetNodeLinks(context.Background(), hub, owner, false)
	if err != nil || got == nil {
		t.Fatalf("GetNodeLinks: %v %v", got, err)
	}
	if got.InboundTotal != 1 || len(got.Inbound) != 1 || got.Inbound[0].URL != "http://in.onion/" || got.Inbound[0].Title != "Inbound page" {
		t.Errorf("inbound = %+v (total %d)", got.Inbound, got.InboundTotal)
	}
	if got.OutboundTotal != 1 || len(got.Outbound) != 1 || got.Outbound[0].Title != "" || got.Outbound[0].Status != "pending" {
		t.Errorf("outbound leaked another tenant's details or a self-link: %+v (total %d)", got.Outbound, got.OutboundTotal)
	}

	stranger := mustUser(t, db, "links-stranger@test.invalid")
	if none, err := db.GetNodeLinks(context.Background(), hub, stranger, false); err != nil || none != nil {
		t.Fatalf("a page outside the caller's graph must be invisible: %+v %v", none, err)
	}

	global, err := db.GetNodeLinks(context.Background(), hub, stranger, true)
	if err != nil || global == nil || global.InboundTotal != 2 || global.OutboundTotal != 1 || len(global.Outbound) != 1 {
		t.Fatalf("global view = %+v %v", global, err)
	}

	for i := 0; i < MaxNodeLinks+5; i++ {
		target := fmt.Sprintf("http://t%03d.onion/", i)
		exec(`INSERT INTO nodes (url, host, processing_status, user_id) VALUES ($1, $2, 'pending', $3)`, target, fmt.Sprintf("t%03d.onion", i), owner)
		exec(`INSERT INTO edges (source_url, target_url, user_id) VALUES ($1, $2, $3)`, hub, target, owner)
	}
	got, err = db.GetNodeLinks(context.Background(), hub, owner, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.OutboundTotal != MaxNodeLinks+6 || len(got.Outbound) != MaxNodeLinks {
		t.Errorf("bounded outbound = %d listed of %d", len(got.Outbound), got.OutboundTotal)
	}
}
