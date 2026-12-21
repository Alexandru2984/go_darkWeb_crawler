package database

import (
	"context"
	"database/sql"
	"fmt"
)

// InsightCount is one labelled bucket of an aggregate.
type InsightCount struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// InsightHub is a site that other sites in the graph link to.
type InsightHub struct {
	Host    string `json:"host"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Inbound int    `json:"inbound"`
}

// InsightTotals are the headline figures of an account's graph.
type InsightTotals struct {
	Nodes     int `json:"nodes"`
	Hosts     int `json:"hosts"`
	Edges     int `json:"edges"`
	Reachable int `json:"reachable"`
	Attempted int `json:"attempted"`
}

// Insights summarises a graph without returning any page content. Every
// figure comes from one read-only snapshot so the numbers on a page agree.
type Insights struct {
	Totals      InsightTotals  `json:"totals"`
	Statuses    []InsightCount `json:"statuses"`
	Categories  []InsightCount `json:"categories"`
	HTTPClasses []InsightCount `json:"http_classes"`
	Failures    []InsightCount `json:"failures"`
	Freshness   []InsightCount `json:"freshness"`
	Servers     []InsightCount `json:"servers"`
	Hubs        []InsightHub   `json:"hubs"`
	Discoveries []TimelineStat `json:"discoveries"`
}

// Bounds on the ranked lists. They keep the response small on a large graph
// and match what the page can show without scrolling past the point.
const (
	insightCategoryLimit = 12
	insightServerLimit   = 8
	insightHubLimit      = 10
	insightDiscoveryDays = 30
)

// GetInsights aggregates the caller's graph, or every graph for an
// administrator with global access, matching GetStats. A statement timeout
// bounds the global case, which scans every tenant's edges.
func (db *DB) GetInsights(ctx context.Context, userID int, isAdmin bool) (*Insights, error) {
	tx, err := db.Conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SET LOCAL statement_timeout = '8s'`); err != nil {
		return nil, err
	}

	out := &Insights{}
	var completed, pending, crawling, failed, blocked, cancelled int
	var c2, c3, c4, c5, noResponse int
	var fresh24h, fresh7d, fresh30d, older, never int
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COUNT(DISTINCT host),
		       COUNT(*) FILTER (WHERE processing_status = 'completed'),
		       COUNT(*) FILTER (WHERE processing_status = 'pending'),
		       COUNT(*) FILTER (WHERE processing_status = 'crawling'),
		       COUNT(*) FILTER (WHERE processing_status = 'failed'),
		       COUNT(*) FILTER (WHERE processing_status = 'blocked'),
		       COUNT(*) FILTER (WHERE processing_status = 'cancelled'),
		       COUNT(*) FILTER (WHERE processing_status = 'completed' AND status_code BETWEEN 200 AND 399),
		       COUNT(*) FILTER (WHERE status_code BETWEEN 200 AND 299),
		       COUNT(*) FILTER (WHERE status_code BETWEEN 300 AND 399),
		       COUNT(*) FILTER (WHERE status_code BETWEEN 400 AND 499),
		       COUNT(*) FILTER (WHERE status_code BETWEEN 500 AND 599),
		       COUNT(*) FILTER (WHERE processing_status = 'failed' AND COALESCE(status_code, 0) = 0),
		       COUNT(*) FILTER (WHERE last_crawled_at >= CURRENT_TIMESTAMP - INTERVAL '1 day'),
		       COUNT(*) FILTER (WHERE last_crawled_at <  CURRENT_TIMESTAMP - INTERVAL '1 day'
		                          AND last_crawled_at >= CURRENT_TIMESTAMP - INTERVAL '7 days'),
		       COUNT(*) FILTER (WHERE last_crawled_at <  CURRENT_TIMESTAMP - INTERVAL '7 days'
		                          AND last_crawled_at >= CURRENT_TIMESTAMP - INTERVAL '30 days'),
		       COUNT(*) FILTER (WHERE last_crawled_at <  CURRENT_TIMESTAMP - INTERVAL '30 days'),
		       COUNT(*) FILTER (WHERE last_crawled_at IS NULL)
		  FROM nodes
		 WHERE (user_id = $1 OR $2)`, userID, isAdmin).Scan(
		&out.Totals.Nodes, &out.Totals.Hosts,
		&completed, &pending, &crawling, &failed, &blocked, &cancelled,
		&out.Totals.Reachable,
		&c2, &c3, &c4, &c5, &noResponse,
		&fresh24h, &fresh7d, &fresh30d, &older, &never)
	if err != nil {
		return nil, fmt.Errorf("insight totals: %w", err)
	}
	out.Totals.Attempted = completed + failed
	// Fixed order: the page assigns each status a stable colour, so the list
	// must not be re-ranked by size.
	out.Statuses = []InsightCount{
		{"completed", completed}, {"pending", pending}, {"crawling", crawling},
		{"failed", failed}, {"blocked", blocked}, {"cancelled", cancelled},
	}
	out.HTTPClasses = []InsightCount{
		{"2xx", c2}, {"3xx", c3}, {"4xx", c4}, {"5xx", c5}, {"no_response", noResponse},
	}
	out.Freshness = []InsightCount{
		{"day", fresh24h}, {"week", fresh7d}, {"month", fresh30d}, {"older", older}, {"never", never},
	}

	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM edges WHERE (user_id = $1 OR $2)`, userID, isAdmin).Scan(&out.Totals.Edges); err != nil {
		return nil, fmt.Errorf("insight edges: %w", err)
	}

	if out.Categories, err = scanInsightCounts(ctx, tx, `
		SELECT COALESCE(category, 'unknown'), COUNT(*)
		  FROM nodes
		 WHERE (user_id = $1 OR $2) AND processing_status = 'completed'
		 GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $3`, userID, isAdmin, insightCategoryLimit); err != nil {
		return nil, fmt.Errorf("insight categories: %w", err)
	}
	if out.Failures, err = scanInsightCounts(ctx, tx, `
		SELECT last_failure_code, COUNT(*)
		  FROM nodes
		 WHERE (user_id = $1 OR $2) AND processing_status = 'failed' AND last_failure_code <> ''
		 GROUP BY 1 ORDER BY 2 DESC, 1`, userID, isAdmin); err != nil {
		return nil, fmt.Errorf("insight failures: %w", err)
	}
	// "nginx/1.25.3 (Ubuntu)" and "nginx" are the same software for this view.
	// The header is chosen by the crawled site, so the family is length-capped.
	if out.Servers, err = scanInsightCounts(ctx, tx, `
		SELECT left(lower(split_part(split_part(btrim(server_header), '/', 1), ' ', 1)), 40) AS family, COUNT(*)
		  FROM nodes
		 WHERE (user_id = $1 OR $2) AND btrim(COALESCE(server_header, '')) <> ''
		 GROUP BY 1 HAVING left(lower(split_part(split_part(btrim(server_header), '/', 1), ' ', 1)), 40) <> ''
		 ORDER BY 2 DESC, 1 LIMIT $3`, userID, isAdmin, insightServerLimit); err != nil {
		return nil, fmt.Errorf("insight servers: %w", err)
	}

	// Hubs are ranked by how many *other* sites link to them: links between
	// the pages of one site say nothing about its standing in the graph.
	rows, err := tx.QueryContext(ctx, `
		WITH links AS (
		  SELECT split_part(source_url, '/', 3) AS src, split_part(target_url, '/', 3) AS dst
		    FROM edges
		   WHERE (user_id = $1 OR $2)
		), ranked AS (
		  SELECT dst, COUNT(DISTINCT src) AS inbound
		    FROM links WHERE src <> dst
		   GROUP BY dst ORDER BY inbound DESC, dst LIMIT $3
		)
		SELECT r.dst, r.inbound, COALESCE(n.url, ''), COALESCE(n.title, '')
		  FROM ranked r
		  LEFT JOIN LATERAL (
		    SELECT url, title FROM nodes
		     WHERE host = r.dst AND (user_id = $1 OR $2)
		     ORDER BY (url = 'http://' || r.dst || '/') DESC, (COALESCE(title, '') <> '') DESC, id
		     LIMIT 1
		  ) n ON TRUE
		 ORDER BY r.inbound DESC, r.dst`, userID, isAdmin, insightHubLimit)
	if err != nil {
		return nil, fmt.Errorf("insight hubs: %w", err)
	}
	out.Hubs = make([]InsightHub, 0, insightHubLimit)
	for rows.Next() {
		var hub InsightHub
		if err := rows.Scan(&hub.Host, &hub.Inbound, &hub.URL, &hub.Title); err != nil {
			rows.Close()
			return nil, err
		}
		out.Hubs = append(out.Hubs, hub)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Zero-filled so a quiet day reads as zero rather than as a missing bar.
	rows, err = tx.QueryContext(ctx, `
		SELECT to_char(d.day, 'YYYY-MM-DD'), COALESCE(found.count, 0)
		  FROM generate_series(CURRENT_DATE - ($3::int - 1), CURRENT_DATE, INTERVAL '1 day') AS d(day)
		  LEFT JOIN (
		    SELECT discovered_at::date AS day, COUNT(*) AS count
		      FROM nodes
		     WHERE (user_id = $1 OR $2) AND discovered_at >= CURRENT_DATE - ($3::int - 1)
		     GROUP BY 1
		  ) found ON found.day = d.day::date
		 ORDER BY d.day`, userID, isAdmin, insightDiscoveryDays)
	if err != nil {
		return nil, fmt.Errorf("insight discoveries: %w", err)
	}
	defer rows.Close()
	out.Discoveries = make([]TimelineStat, 0, insightDiscoveryDays)
	for rows.Next() {
		var day TimelineStat
		if err := rows.Scan(&day.Date, &day.Count); err != nil {
			return nil, err
		}
		out.Discoveries = append(out.Discoveries, day)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

func scanInsightCounts(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]InsightCount, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]InsightCount, 0)
	for rows.Next() {
		var c InsightCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
