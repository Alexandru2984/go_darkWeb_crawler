package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MaxAPIKeys bounds the keys one account holds, whatever their state. Expired
// and disabled keys count too, so the table cannot grow without the owner
// deleting keys they no longer use.
const MaxAPIKeys = 10

// ErrTooManyAPIKeys reports that the account already holds MaxAPIKeys keys.
var ErrTooManyAPIKeys = errors.New("too many api keys")

// API key states as the owner sees them.
const (
	APIKeyActive   = "active"
	APIKeyExpired  = "expired"
	APIKeyDisabled = "disabled" // the account's token_version moved on
)

// APIKey is the owner's view of a key. The secret itself is never stored.
type APIKey struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	Scope      string `json:"scope"`
	State      string `json:"state"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

// APIKeyPrincipal is what an authenticated key resolves to.
type APIKeyPrincipal struct {
	KeyID        int
	UserID       int
	Scope        string
	TokenVersion int
}

const apiKeyColumns = `
	k.id, k.name, k.prefix, k.scope,
	CASE WHEN k.token_version <> u.token_version THEN 'disabled'
	     WHEN k.expires_at <= CURRENT_TIMESTAMP THEN 'expired'
	     ELSE 'active' END,
	to_char(k.created_at, 'YYYY-MM-DD HH24:MI:SS'),
	to_char(k.expires_at, 'YYYY-MM-DD HH24:MI:SS'),
	COALESCE(to_char(k.last_used_at, 'YYYY-MM-DD HH24:MI:SS'), '')`

func scanAPIKey(row interface{ Scan(...any) error }) (APIKey, error) {
	var k APIKey
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scope, &k.State, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt)
	return k, err
}

// CreateAPIKey stores a new key bound to the owner's current token_version.
// The owner's row is locked so two concurrent requests cannot both pass the
// count check.
func (db *DB) CreateAPIKey(ctx context.Context, userID int, name, scope string, ttl time.Duration, tokenHash []byte, prefix string) (APIKey, error) {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return APIKey{}, err
	}
	defer tx.Rollback()

	var held int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(new(int)); err != nil {
		return APIKey{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_keys WHERE user_id = $1`, userID).Scan(&held); err != nil {
		return APIKey{}, err
	}
	if held >= MaxAPIKeys {
		return APIKey{}, ErrTooManyAPIKeys
	}
	key, err := scanAPIKey(tx.QueryRowContext(ctx, `
		WITH k AS (
			INSERT INTO api_keys (user_id, name, token_hash, prefix, scope, token_version, expires_at)
			SELECT id, $2, $3, $4, $5, token_version, CURRENT_TIMESTAMP + make_interval(secs => $6)
			  FROM users WHERE id = $1
			RETURNING *
		)
		SELECT `+apiKeyColumns+` FROM k JOIN users u ON u.id = k.user_id`,
		userID, name, tokenHash, prefix, scope, ttl.Seconds()))
	if err != nil {
		return APIKey{}, err
	}
	return key, tx.Commit()
}

// ListAPIKeys returns the owner's keys, newest first.
func (db *DB) ListAPIKeys(ctx context.Context, userID int) ([]APIKey, error) {
	rows, err := db.Conn.QueryContext(ctx, `
		SELECT `+apiKeyColumns+`
		  FROM api_keys k JOIN users u ON u.id = k.user_id
		 WHERE k.user_id = $1
		 ORDER BY k.created_at DESC, k.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []APIKey{}
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// DeleteAPIKey revokes a key by deleting it. The user_id condition stops a
// caller deleting another account's key by guessing its ID.
func (db *DB) DeleteAPIKey(ctx context.Context, userID, keyID int) (bool, error) {
	res, err := db.Conn.ExecContext(ctx, `DELETE FROM api_keys WHERE id = $1 AND user_id = $2`, keyID, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// apiKeyTouchInterval throttles last_used_at writes, as for sessions.
const apiKeyTouchInterval = 5 * time.Minute

// AuthenticateAPIKey resolves a key's hash to its owner, or nil when the key
// is unknown, expired or disabled. A successful lookup refreshes last_used_at
// at most once per apiKeyTouchInterval.
func (db *DB) AuthenticateAPIKey(ctx context.Context, tokenHash []byte) (*APIKeyPrincipal, error) {
	var p APIKeyPrincipal
	err := db.Conn.QueryRowContext(ctx, `
		WITH k AS (
			SELECT k.id, k.user_id, k.scope, u.token_version
			  FROM api_keys k JOIN users u ON u.id = k.user_id
			 WHERE k.token_hash = $1
			   AND k.expires_at > CURRENT_TIMESTAMP
			   AND k.token_version = u.token_version
		), touched AS (
			UPDATE api_keys a SET last_used_at = CURRENT_TIMESTAMP
			  FROM k
			 WHERE a.id = k.id
			   AND (a.last_used_at IS NULL OR a.last_used_at < CURRENT_TIMESTAMP - make_interval(secs => $2))
		)
		SELECT id, user_id, scope, token_version FROM k`,
		tokenHash, apiKeyTouchInterval.Seconds()).Scan(&p.KeyID, &p.UserID, &p.Scope, &p.TokenVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
