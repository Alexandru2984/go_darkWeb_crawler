package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"onion-spider/internal/auth"
	"onion-spider/internal/database"
)

type contextKey string

const (
	userContextKey        contextKey = "user"
	dbRoleContextKey      contextKey = "db_role"
	adminAccessContextKey contextKey = "admin_access"
	dbEmailContextKey     contextKey = "db_email"
	authSourceContextKey  contextKey = "auth_source"
	networkContextKey     contextKey = "client_network"
)

// How a request proved its identity. CSRFProtect keys off this: only
// cookie-borne credentials can be attached by the browser automatically, so
// only they need the double-submit check.
const (
	authSourceHeader = "header"
	authSourceCookie = "cookie"
)

// JWTMiddleware extracts claims from the Authorization header, or failing that
// from the session cookie.
// Neither present: pass-through (public endpoints work).
// Present but invalid: 401 (do not allow forged tokens to pass as unauthenticated).
func JWTMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The explicit header wins over the cookie. A caller who bothered to
		// set Authorization means it, and honouring the ambient cookie instead
		// would silently run the request as whoever the browser is logged in
		// as rather than as the presented token.
		// Personal API keys are resolved by APIKeyAuth, which needs the
		// database; they are not JWTs and must not be parsed as one.
		if _, isKey := bearerAPIKey(r); isKey {
			next.ServeHTTP(w, r)
			return
		}
		tokenStr, source := "", ""
		if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr, source = strings.TrimPrefix(authHeader, "Bearer "), authSourceHeader
		} else if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			tokenStr, source = c.Value, authSourceCookie
		}
		if tokenStr == "" {
			next.ServeHTTP(w, r)
			return
		}

		claims, err := auth.ValidateToken(tokenStr)
		if err != nil {
			// A stale cookie is the ordinary end of a session, not an attack:
			// clear it so the browser stops replaying a token that will keep
			// failing, and the user lands back on the login form.
			if source == authSourceCookie {
				clearSessionCookies(w, r)
			}
			WriteJSONError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, claims)
		ctx = context.WithValue(ctx, authSourceContextKey, source)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// AuthSource reports whether credentials arrived in a header or a cookie.
// Empty when the request is unauthenticated.
func AuthSource(r *http.Request) string {
	s, _ := r.Context().Value(authSourceContextKey).(string)
	return s
}

// RequireAuth refuses requests without a valid JWT in context.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(userContextKey).(*auth.Claims); !ok {
			WriteJSONError(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// LoadDBRole reads the current role and token_version from the DB and stores
// the role in the request context. It serves three purposes, all bypassing the
// (cacheable, 4h-lived) JWT claims:
//   - an admin demoted via SQL UPDATE loses privileges on the next request;
//   - a token whose version is stale (revoked via password reset / logout-all)
//     is rejected with 401;
//   - a token for a since-deleted user is rejected with 401.
//
// The role from JWT claims is NEVER used for authz.
func LoadDBRole(db *database.DB, requireAdminMFA bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid := GetUserID(r)
			if uid == 0 {
				next.ServeHTTP(w, r)
				return
			}
			email, role, tokenVersion, mfaEnabled, found, err := db.GetUserAuthInfo(uid)
			if err != nil {
				slog.ErrorContext(r.Context(), "load_db_role_failed", "uid", uid, "err", err)
				WriteJSONError(w, http.StatusInternalServerError, "Internal error")
				return
			}
			if !found {
				WriteJSONError(w, http.StatusUnauthorized, "Session no longer valid")
				return
			}
			claims, _ := r.Context().Value(userContextKey).(*auth.Claims)
			if claims != nil && claims.TokenVersion != tokenVersion {
				WriteJSONError(w, http.StatusUnauthorized, "Session has been revoked, please log in again")
				return
			}
			// Per-device revocation. token_version can only invalidate every
			// token at once, so signing one device out has to be checked here,
			// against the session the token names.
			//
			// A token minted before sessions existed carries no handle. Those
			// are honoured until they expire rather than rejected: the
			// alternative is signing every user out on deploy to enforce a
			// capability none of their tokens could have had.
			viaAPIKey := AuthSource(r) == authSourceAPIKey
			if mfaEnabled && claims.SessionID == "" && !viaAPIKey {
				clearSessionCookies(w, r)
				WriteJSONError(w, http.StatusUnauthorized, "Sign in again with two-factor authentication")
				return
			}
			if claims.SessionID != "" {
				active, err := db.SessionActive(uid, claims.SessionID)
				if err != nil {
					slog.ErrorContext(r.Context(), "session_lookup_failed", "uid", uid, "err", err)
					WriteJSONError(w, http.StatusInternalServerError, "Internal error")
					return
				}
				if !active {
					clearSessionCookies(w, r)
					WriteJSONError(w, http.StatusUnauthorized, "This session has been signed out")
					return
				}
				// Best-effort and throttled; a failure here must not fail the
				// request, since it only affects a display value.
				if err := db.TouchSession(claims.SessionID, sessionTouchInterval); err != nil {
					slog.WarnContext(r.Context(), "session_touch_failed", "err", err)
				}
			}
			// An API key acts as an ordinary account whatever its owner's
			// role: a long-lived credential in a script must never be able to
			// read every tenant's data or reach administration.
			if viaAPIKey {
				role = "user"
			}
			ctx := context.WithValue(r.Context(), dbRoleContextKey, role)
			ctx = context.WithValue(ctx, dbEmailContextKey, email)
			ctx = context.WithValue(ctx, adminAccessContextKey, role == "admin" && (!requireAdminMFA || mfaEnabled))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// sessionTouchInterval is how stale a session's last-used timestamp may get
// before a request refreshes it. Writing on every request would put a row
// update behind every read in the API for a value nobody needs to the second.
const sessionTouchInterval = 5 * time.Minute

// RequireAdminDB enforces the administrative privileges loaded by LoadDBRole.
func RequireAdminDB(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsAdmin(r) {
			WriteJSONError(w, http.StatusForbidden, "Admin role required")
			return
		}
		if !HasAdminAccess(r) {
			WriteJSONError(w, http.StatusForbidden,
				"Administrative actions require two-factor authentication. Enable it in Account security.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// HasAdminAccess includes the configured second-factor policy. Use it when
// selecting global data or exempting the caller from user limits.
func HasAdminAccess(r *http.Request) bool {
	allowed, _ := r.Context().Value(adminAccessContextKey).(bool)
	return allowed
}

func sessionVersion(r *http.Request) int {
	return r.Context().Value(userContextKey).(*auth.Claims).TokenVersion
}

// GetUserID returns the authenticated user's ID, or 0 if no valid JWT was provided.
func GetUserID(r *http.Request) int {
	claims, ok := r.Context().Value(userContextKey).(*auth.Claims)
	if !ok || claims == nil {
		return 0
	}
	return claims.UserID
}

// IsAdmin reads the role from the DB (via LoadDBRole middleware), NOT from JWT claims.
// Ensures a demoted admin loses privileges immediately, without waiting for JWT expiry.
// Returns false if LoadDBRole did not run (public endpoint).
func IsAdmin(r *http.Request) bool {
	role, ok := r.Context().Value(dbRoleContextKey).(string)
	return ok && role == "admin"
}

// GetDBEmail returns the live account email loaded alongside authorization
// state. Email is intentionally absent from the portable JWT credential.
func GetDBEmail(r *http.Request) string {
	email, _ := r.Context().Value(dbEmailContextKey).(string)
	return email
}
