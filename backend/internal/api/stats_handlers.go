package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"onion-spider/internal/database"
)

func (d *deps) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var resp struct {
		Status        string `json:"status"`
		DBConnected   bool   `json:"db_connected"`
		NodesCrawled  int    `json:"nodes_crawled"`
		PendingNodes  int    `json:"pending_nodes"`
		FailedNodes   int    `json:"failed_nodes"`
		CrawlingNodes int    `json:"crawling_nodes"`
		BlockedNodes  int    `json:"blocked_nodes"`
		TotalEdges    int    `json:"total_edges"`
		ActiveWorkers int    `json:"active_workers"`
	}
	resp.Status = "online"
	resp.ActiveWorkers = d.cfg.Workers
	stats, err := d.cfg.DB.GetStats(GetUserID(r), HasAdminAccess(r))
	if err == nil {
		resp.DBConnected = true
		resp.NodesCrawled = stats.NodesCrawled
		resp.PendingNodes = stats.PendingNodes
		resp.FailedNodes = stats.FailedNodes
		resp.CrawlingNodes = stats.CrawlingNodes
		resp.BlockedNodes = stats.BlockedNodes
		resp.TotalEdges = stats.TotalEdges
	}
	json.NewEncoder(w).Encode(resp)
}

func (d *deps) handleTimeline(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	stats, err := d.cfg.DB.GetTimelineStats(GetUserID(r), HasAdminAccess(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "get_timeline_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	if stats == nil {
		stats = []database.TimelineStat{}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"timeline": stats})
}

// handleInsights returns aggregate figures for the caller's graph — or every
// graph, for an administrator with global access, exactly like /api/status. It
// carries hostnames and titles but never page content.
func (d *deps) handleInsights(w http.ResponseWriter, r *http.Request) {
	if !d.insightsLim.Allow(RequestKey(r)) {
		WriteJSONError(w, http.StatusTooManyRequests, "Too many requests. Please wait a minute.")
		return
	}
	global := HasAdminAccess(r)
	insights, err := d.cfg.DB.GetInsights(r.Context(), GetUserID(r), global)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		slog.ErrorContext(r.Context(), "get_insights_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	scope := "account"
	if global {
		scope = "all"
	}
	writeNoStoreJSON(w, http.StatusOK, struct {
		Scope string `json:"scope"`
		*database.Insights
	}{scope, insights})
}
