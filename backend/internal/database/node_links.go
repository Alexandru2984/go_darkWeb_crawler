package database

import (
	"context"
	"database/sql"
)

// NodeLink is one neighbour of a page in the link graph.
type NodeLink struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// NodeLinks lists the pages linking to a page and the pages it links to.
// Totals count every neighbour; the lists stop at MaxNodeLinks each.
type NodeLinks struct {
	Inbound       []NodeLink `json:"inbound"`
	Outbound      []NodeLink `json:"outbound"`
	InboundTotal  int        `json:"inbound_total"`
	OutboundTotal int        `json:"outbound_total"`
}

// MaxNodeLinks bounds each direction. A directory page can link to thousands
// of sites; the inspector shows the first page and reports the total.
const MaxNodeLinks = 50

// GetNodeLinks returns the neighbours of a page the caller can see, or nil when
// the page is not in the caller's graph. Edges and neighbour details are read
// with the same tenant rule as the page itself, so a neighbour another account
// crawled never contributes a title or a status.
func (db *DB) GetNodeLinks(ctx context.Context, nodeURL string, userID int, isAdmin bool) (*NodeLinks, error) {
	tx, err := db.Conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var visible bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM nodes WHERE url = $1 AND (user_id = $2 OR $3))`,
		nodeURL, userID, isAdmin).Scan(&visible); err != nil {
		return nil, err
	}
	if !visible {
		return nil, nil
	}

	out := &NodeLinks{}
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(DISTINCT source_url) FROM edges
		         WHERE target_url = $1 AND source_url <> $1 AND (user_id = $2 OR $3)),
		       (SELECT COUNT(DISTINCT target_url) FROM edges
		         WHERE source_url = $1 AND target_url <> $1 AND (user_id = $2 OR $3))`,
		nodeURL, userID, isAdmin).Scan(&out.InboundTotal, &out.OutboundTotal); err != nil {
		return nil, err
	}

	// DISTINCT ON collapses the same neighbour recorded by several accounts in
	// the administrator's global view; the details come from the edge's owner.
	list := func(neighbour, anchor string) ([]NodeLink, error) {
		rows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT ON (e.`+neighbour+`) e.`+neighbour+`, COALESCE(n.title, ''), COALESCE(n.processing_status, '')
			  FROM edges e
			  LEFT JOIN nodes n ON n.url = e.`+neighbour+` AND n.user_id = e.user_id
			 WHERE e.`+anchor+` = $1 AND e.`+neighbour+` <> $1 AND (e.user_id = $2 OR $3)
			 ORDER BY e.`+neighbour+`, (n.title IS NULL)
			 LIMIT $4`, nodeURL, userID, isAdmin, MaxNodeLinks)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		links := make([]NodeLink, 0)
		for rows.Next() {
			var link NodeLink
			if err := rows.Scan(&link.URL, &link.Title, &link.Status); err != nil {
				return nil, err
			}
			links = append(links, link)
		}
		return links, rows.Err()
	}
	if out.Inbound, err = list("source_url", "target_url"); err != nil {
		return nil, err
	}
	if out.Outbound, err = list("target_url", "source_url"); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}
