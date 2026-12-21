package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type createdKey struct {
	Key struct {
		ID     int    `json:"id"`
		Prefix string `json:"prefix"`
		Scope  string `json:"scope"`
		State  string `json:"state"`
	} `json:"key"`
	Token string `json:"token"`
}

func createAPIKey(t *testing.T, h http.Handler, session, password, scope string) createdKey {
	t.Helper()
	body := `{"name":"script","scope":"` + scope + `","expires_in_days":30,"password":"` + password + `"}`
	rr := doWithBody(t, h, http.MethodPost, "/api/auth/api-keys", session, strings.NewReader(body))
	if rr.Code != http.StatusCreated {
		t.Fatalf("create %s key = %d: %s", scope, rr.Code, rr.Body.String())
	}
	var out createdKey
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !wellFormedAPIKey(out.Token) || !strings.HasPrefix(out.Token, out.Key.Prefix) || out.Key.State != "active" {
		t.Fatalf("unexpected key response: %+v", out)
	}
	return out
}

func TestAPIKeysActAsTheirOwnerOnly(t *testing.T) {
	h, db := newAPI(t)
	const password = "correct horse battery staple"
	adminID, adminSession := mkVerifiedUser(t, db, "keys-admin@test.invalid", password, "admin")
	otherID, _ := mkUser(t, db, "keys-other@test.invalid", "user")
	if _, err := db.Conn.Exec(`INSERT INTO nodes (url, host, processing_status, user_id) VALUES
		('http://`+apiTestOnionHost+`/', '`+apiTestOnionHost+`', 'completed', $1),
		('http://`+apiTestOnionHost+`/other', '`+apiTestOnionHost+`', 'completed', $2)`, adminID, otherID); err != nil {
		t.Fatal(err)
	}

	wrong := `{"name":"x","scope":"read","expires_in_days":30,"password":"wrong password"}`
	if rr := doWithBody(t, h, http.MethodPost, "/api/auth/api-keys", adminSession, strings.NewReader(wrong)); rr.Code != http.StatusForbidden {
		t.Fatalf("wrong password = %d, want 403", rr.Code)
	}
	for _, bad := range []string{
		`{"name":"","scope":"read","expires_in_days":30,"password":"p"}`,
		`{"name":"x","scope":"admin","expires_in_days":30,"password":"p"}`,
		`{"name":"x","scope":"read","expires_in_days":0,"password":"p"}`,
		`{"name":"x","scope":"read","expires_in_days":3650,"password":"p"}`,
	} {
		if rr := doWithBody(t, h, http.MethodPost, "/api/auth/api-keys", adminSession, strings.NewReader(bad)); rr.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, rr.Code)
		}
	}

	read := createAPIKey(t, h, adminSession, password, "read")
	crawl := createAPIKey(t, h, adminSession, password, "crawl")

	list := do(t, h, http.MethodGet, "/api/auth/api-keys", adminSession)
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), read.Token) || !strings.Contains(list.Body.String(), read.Key.Prefix) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}

	// An administrator's key sees only the administrator's own graph.
	rr := do(t, h, http.MethodGet, "/api/nodes", read.Token)
	if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "/other") || !strings.Contains(rr.Body.String(), apiTestOnionHost) {
		t.Fatalf("nodes via key = %d %s", rr.Code, rr.Body.String())
	}
	if rr := do(t, h, http.MethodGet, "/api/admin/users", crawl.Token); rr.Code != http.StatusForbidden {
		t.Fatalf("admin route via key = %d, want 403", rr.Code)
	}

	// Keys reach only the allowlisted surface; a key cannot manage keys,
	// sessions or the account it belongs to.
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/auth/api-keys"},
		{http.MethodPost, "/api/auth/api-keys"},
		{http.MethodDelete, "/api/auth/api-keys/" + strconv.Itoa(read.Key.ID)},
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/auth/logout-all"},
		{http.MethodGet, "/api/privacy/export"},
		{http.MethodPost, "/api/privacy/account/delete"},
		{http.MethodGet, "/api/nodes/"},
	} {
		if rr := doWithBody(t, h, c.method, c.path, crawl.Token, strings.NewReader(`{}`)); rr.Code != http.StatusForbidden {
			t.Errorf("%s %s via key = %d, want 403", c.method, c.path, rr.Code)
		}
	}

	crawlBody := `{"url":"http://` + apiTestOnionHost + `/fresh"}`
	if rr := doWithBody(t, h, http.MethodPost, "/api/crawl", read.Token, strings.NewReader(crawlBody)); rr.Code != http.StatusForbidden {
		t.Fatalf("crawl via read key = %d, want 403", rr.Code)
	}
	// Header credentials need no CSRF token, exactly like a bearer session.
	if rr := doWithBody(t, h, http.MethodPost, "/api/crawl", crawl.Token, strings.NewReader(crawlBody)); rr.Code != http.StatusOK && rr.Code != http.StatusAccepted {
		t.Fatalf("crawl via crawl key = %d: %s", rr.Code, rr.Body.String())
	}

	for _, bad := range []string{"osk_short", read.Token[:len(read.Token)-1] + "!", "osk_" + strings.Repeat("A", apiKeySecretLen)} {
		if rr := do(t, h, http.MethodGet, "/api/nodes", bad); rr.Code != http.StatusUnauthorized {
			t.Errorf("key %q = %d, want 401", bad, rr.Code)
		}
	}

	// Another account cannot delete the key; its owner can, and it stops working.
	_, otherSession := mkUser(t, db, "keys-third@test.invalid", "user")
	if rr := do(t, h, http.MethodDelete, "/api/auth/api-keys/"+strconv.Itoa(read.Key.ID), otherSession); rr.Code != http.StatusNotFound {
		t.Fatalf("foreign delete = %d, want 404", rr.Code)
	}
	if rr := do(t, h, http.MethodDelete, "/api/auth/api-keys/"+strconv.Itoa(read.Key.ID), adminSession); rr.Code != http.StatusOK {
		t.Fatalf("delete = %d", rr.Code)
	}
	if rr := do(t, h, http.MethodGet, "/api/nodes", read.Token); rr.Code != http.StatusUnauthorized {
		t.Fatalf("deleted key = %d, want 401", rr.Code)
	}

	// Signing out everywhere disables every key along with every session.
	if err := db.BumpTokenVersion(adminID); err != nil {
		t.Fatal(err)
	}
	if rr := do(t, h, http.MethodGet, "/api/nodes", crawl.Token); rr.Code != http.StatusUnauthorized {
		t.Fatalf("key after sign-out-everywhere = %d, want 401", rr.Code)
	}
	keys, err := db.ListAPIKeys(t.Context(), adminID)
	if err != nil || len(keys) != 1 || keys[0].State != "disabled" {
		t.Fatalf("keys after sign-out-everywhere = %+v %v, want one disabled", keys, err)
	}
}
