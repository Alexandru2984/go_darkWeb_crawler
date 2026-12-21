package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"

	"onion-spider/internal/auth"
	"onion-spider/internal/database"
)

// Personal API keys: "osk_" followed by 32 random bytes in unpadded base64url.
// The fixed shape lets a malformed key be refused before any database work,
// and lets secret scanners recognise a leaked key.
const (
	apiKeyPrefix     = "osk_"
	apiKeySecretLen  = 43 // base64.RawURLEncoding of 32 bytes
	apiKeyLen        = len(apiKeyPrefix) + apiKeySecretLen
	apiKeyShownChars = len(apiKeyPrefix) + 8
	authSourceAPIKey = "api_key"
	apiKeyMaxName    = 60
)

const (
	apiScopeRead  = "read"
	apiScopeCrawl = "crawl"
)

// apiKeyLifetimes are the expiries a key may be given. There is deliberately
// no "never": a forgotten key in an old script should stop working on its own.
var apiKeyLifetimes = map[int]bool{7: true, 30: true, 90: true, 365: true}

// apiKeyRoutes is the whole surface an API key can reach, by exact method and
// path. Everything else (account, sessions, two-factor, privacy, annotations,
// administration) needs an interactive session. A key never carries an
// administrator's global access either: it sees its owner's own graph.
var apiKeyRoutes = map[string]string{
	"GET /api/status":              apiScopeRead,
	"GET /api/nodes":               apiScopeRead,
	"POST /api/node":               apiScopeRead,
	"POST /api/node/links":         apiScopeRead,
	"GET /api/edges":               apiScopeRead,
	"POST /api/search":             apiScopeRead,
	"POST /api/browse":             apiScopeRead,
	"GET /api/tags":                apiScopeRead,
	"GET /api/queue":               apiScopeRead,
	"GET /api/stats/timeline":      apiScopeRead,
	"GET /api/insights":            apiScopeRead,
	"GET /api/export":              apiScopeRead,
	"POST /api/crawl/bulk/preview": apiScopeRead,
	"POST /api/crawl":              apiScopeCrawl,
	"POST /api/recrawl":            apiScopeCrawl,
	"POST /api/crawl/bulk":         apiScopeCrawl,
}

// apiKeyAllows reports whether a key with the given scope may call the route.
// The crawl scope includes everything read allows.
func apiKeyAllows(scope, method, path string) bool {
	need, ok := apiKeyRoutes[method+" "+path]
	if !ok {
		return false
	}
	return need == apiScopeRead || scope == apiScopeCrawl
}

func wellFormedAPIKey(token string) bool {
	if len(token) != apiKeyLen || !strings.HasPrefix(token, apiKeyPrefix) {
		return false
	}
	for _, c := range token[len(apiKeyPrefix):] {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func hashAPIKey(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// bearerAPIKey returns the API key carried by the Authorization header, if
// the header carries one rather than a session token.
func bearerAPIKey(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, apiKeyPrefix) {
		return "", false
	}
	return token, true
}

// APIKeyAuth authenticates requests presenting a personal API key. It sits
// beside JWTMiddleware, which leaves such requests alone, and gives them the
// same claims shape so the rest of the chain (LoadDBRole, RequireAuth, every
// handler's tenant filter) treats them like the owner's session. The route
// allowlist is enforced here, before any handler runs.
func APIKeyAuth(db *database.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerAPIKey(r)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			if !wellFormedAPIKey(token) {
				WriteJSONError(w, http.StatusUnauthorized, "Invalid or expired API key")
				return
			}
			key, err := db.AuthenticateAPIKey(r.Context(), hashAPIKey(token))
			if err != nil {
				slog.ErrorContext(r.Context(), "api_key_lookup_failed", "err", err)
				WriteJSONError(w, http.StatusInternalServerError, "Internal error")
				return
			}
			if key == nil {
				WriteJSONError(w, http.StatusUnauthorized, "Invalid or expired API key")
				return
			}
			if !apiKeyAllows(key.Scope, r.Method, r.URL.Path) {
				WriteJSONError(w, http.StatusForbidden, "This API key cannot use this endpoint")
				return
			}
			ctx := context.WithValue(r.Context(), userContextKey,
				&auth.Claims{UserID: key.UserID, TokenVersion: key.TokenVersion})
			ctx = context.WithValue(ctx, authSourceContextKey, authSourceAPIKey)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newAPIKeyToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(secret), nil
}

func cleanAPIKeyName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > apiKeyMaxName {
		return "", false
	}
	for _, c := range name {
		if unicode.IsControl(c) {
			return "", false
		}
	}
	return name, true
}

func (d *deps) handleAPIKeys(w http.ResponseWriter, r *http.Request) {
	uid := GetUserID(r)
	keys, err := d.cfg.DB.ListAPIKeys(r.Context(), uid)
	if err != nil {
		slog.ErrorContext(r.Context(), "list_api_keys_failed", "uid", uid, "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	writeNoStoreJSON(w, http.StatusOK, map[string]any{"keys": keys, "max": database.MaxAPIKeys})
}

// handleAPIKeyCreate issues a key. The current password is required: a key
// outlives the session that created it, so a stolen session cookie alone must
// not be enough to mint one. The secret is returned in this response only.
func (d *deps) handleAPIKeyCreate(w http.ResponseWriter, r *http.Request) {
	uid := GetUserID(r)
	var req struct {
		Name     string `json:"name"`
		Scope    string `json:"scope"`
		Days     int    `json:"expires_in_days"`
		Password string `json:"password"`
	}
	if !decodeJSONBody(w, r, 2048, &req) {
		return
	}
	name, ok := cleanAPIKeyName(req.Name)
	if !ok {
		WriteJSONError(w, http.StatusBadRequest, "Give the key a name of up to 60 characters.")
		return
	}
	if req.Scope != apiScopeRead && req.Scope != apiScopeCrawl {
		WriteJSONError(w, http.StatusBadRequest, "Scope must be read or crawl.")
		return
	}
	if !apiKeyLifetimes[req.Days] {
		WriteJSONError(w, http.StatusBadRequest, "Expiry must be 7, 30, 90 or 365 days.")
		return
	}
	if !d.sensitiveLim.Allow(RequestKey(r)) {
		WriteJSONError(w, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
		return
	}
	release, ok := d.acquirePasswordSlot(w)
	if !ok {
		return
	}
	defer release()

	user, err := d.cfg.DB.GetUserByEmail(GetDBEmail(r))
	if err != nil || user == nil {
		slog.ErrorContext(r.Context(), "api_key_user_lookup_failed", "uid", uid, "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	if !auth.CheckPasswordHash(req.Password, user.PasswordHash) {
		d.logAuthEvent("api_key_create_fail", user.Email, ClientIP(r))
		WriteJSONError(w, http.StatusForbidden, "Invalid credentials")
		return
	}

	token, err := newAPIKeyToken()
	if err != nil {
		slog.ErrorContext(r.Context(), "api_key_generate_failed", "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	key, err := d.cfg.DB.CreateAPIKey(r.Context(), uid, name, req.Scope,
		time.Duration(req.Days)*24*time.Hour, hashAPIKey(token), token[:apiKeyShownChars])
	if errors.Is(err, database.ErrTooManyAPIKeys) {
		WriteJSONError(w, http.StatusConflict, "You already have the maximum number of API keys. Delete one you no longer use.")
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "api_key_create_failed", "uid", uid, "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	d.logAuthEvent("api_key_created", user.Email, ClientIP(r))
	slog.InfoContext(r.Context(), "api_key_created", "uid", uid, "key", key.ID, "scope", key.Scope)
	writeNoStoreJSON(w, http.StatusCreated, map[string]any{"key": key, "token": token})
}

func (d *deps) handleAPIKeyDelete(w http.ResponseWriter, r *http.Request) {
	uid := GetUserID(r)
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		WriteJSONError(w, http.StatusBadRequest, "Invalid key id")
		return
	}
	deleted, err := d.cfg.DB.DeleteAPIKey(r.Context(), uid, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "api_key_delete_failed", "uid", uid, "err", err)
		WriteJSONError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	if !deleted {
		WriteJSONError(w, http.StatusNotFound, "Key not found")
		return
	}
	d.logAuthEvent("api_key_deleted", GetDBEmail(r), ClientIP(r))
	slog.InfoContext(r.Context(), "api_key_deleted", "uid", uid, "key", id)
	writeNoStoreJSON(w, http.StatusOK, map[string]string{"message": "API key deleted."})
}
