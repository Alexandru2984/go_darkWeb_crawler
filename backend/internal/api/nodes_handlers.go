package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"onion-spider/internal/database"
)

func (d *deps) handleNodes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	limit, offset := ParsePagination(r)
	category, status := r.URL.Query().Get("category"), r.URL.Query().Get("status")
	if !validateNodeFilters(w, category, status) {
		return
	}
	nodes, err := d.cfg.DB.GetNodes(r.Context(), category, status, limit+1, offset, GetUserID(r), HasAdminAccess(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "get_nodes_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	writeNodePage(w, nodes, limit)
}

func (d *deps) handleNode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		URL string `json:"url"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2300)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		WriteJSONError(w, http.StatusBadRequest, "Invalid body")
		return
	}
	nodeURL := NormalizeOnionURL(req.URL)
	if nodeURL == "" {
		WriteJSONError(w, http.StatusBadRequest, "A valid onion URL is required")
		return
	}
	node, err := d.cfg.DB.GetNodeByURL(nodeURL, GetUserID(r), HasAdminAccess(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "get_node_failed", "url", nodeURL, "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	if node == nil {
		WriteJSONError(w, http.StatusNotFound, "Node not found")
		return
	}
	json.NewEncoder(w).Encode(node)
}

func (d *deps) handleEdges(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	limit, offset := ParsePagination(r)
	edges, err := d.cfg.DB.GetEdges(limit, offset, GetUserID(r), HasAdminAccess(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "get_edges_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	json.NewEncoder(w).Encode(edges)
}

func (d *deps) handleSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !d.searchLim.Allow(RequestKey(r)) {
		WriteJSONError(w, http.StatusTooManyRequests, "Rate limit exceeded — max 60 searches/minute")
		return
	}
	var req struct {
		Query    string `json:"q"`
		Category string `json:"category,omitempty"`
		Status   string `json:"status,omitempty"`
	}
	if !decodeJSONBody(w, r, 4096, &req) {
		return
	}
	q := strings.TrimSpace(req.Query)
	if q == "" {
		WriteJSONError(w, http.StatusBadRequest, "Search query is required")
		return
	}
	if err := database.ValidateSearchCriteria(q, req.Category, req.Status); err != nil {
		WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, offset := ParsePagination(r)
	nodes, err := d.cfg.DB.SearchNodes(r.Context(), q, req.Category, req.Status, limit+1, offset, GetUserID(r), HasAdminAccess(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "search_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	writeNodePage(w, nodes, limit)
}

func validateNodeFilters(w http.ResponseWriter, category, status string) bool {
	if len(category) > 50 {
		WriteJSONError(w, http.StatusBadRequest, "Category too long")
		return false
	}
	switch status {
	case "", "pending", "crawling", "completed", "failed", "blocked", "cancelled":
		return true
	default:
		WriteJSONError(w, http.StatusBadRequest, "Invalid crawl status")
		return false
	}
}

func writeNodePage(w http.ResponseWriter, nodes []database.Node, limit int) {
	if len(nodes) > limit {
		w.Header().Set("X-Has-More", "true")
		nodes = nodes[:limit]
	}
	json.NewEncoder(w).Encode(nodes)
}

// handleNodeLinks returns a page's neighbours in the link graph. The address
// travels in the body, like every other per-site lookup, so it never reaches a
// request line, browser history or a proxy log. A page outside the caller's
// graph answers 404 whether or not someone else crawled it.
func (d *deps) handleNodeLinks(w http.ResponseWriter, r *http.Request) {
	if !d.searchLim.Allow(RequestKey(r)) {
		WriteJSONError(w, http.StatusTooManyRequests, "Too many requests. Please wait a minute.")
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if !decodeJSONBody(w, r, 2300, &req) {
		return
	}
	nodeURL := NormalizeOnionURL(req.URL)
	if nodeURL == "" {
		WriteJSONError(w, http.StatusBadRequest, "A valid onion URL is required")
		return
	}
	links, err := d.cfg.DB.GetNodeLinks(r.Context(), nodeURL, GetUserID(r), HasAdminAccess(r))
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		slog.ErrorContext(r.Context(), "get_node_links_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	if links == nil {
		WriteJSONError(w, http.StatusNotFound, "Node not found")
		return
	}
	writeNoStoreJSON(w, http.StatusOK, links)
}
