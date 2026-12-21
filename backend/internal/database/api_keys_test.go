package database

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func TestAPIKeyLifecycle(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	owner := mustUser(t, db, "apikey-owner@test.invalid")
	other := mustUser(t, db, "apikey-other@test.invalid")
	hash := func(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

	key, err := db.CreateAPIKey(ctx, owner, "ci", "read", 24*time.Hour, hash(1), "osk_aaaaaaaa")
	if err != nil || key.State != APIKeyActive || key.Scope != "read" || key.LastUsedAt != "" {
		t.Fatalf("CreateAPIKey = %+v %v", key, err)
	}
	p, err := db.AuthenticateAPIKey(ctx, hash(1))
	if err != nil || p == nil || p.UserID != owner || p.Scope != "read" || p.KeyID != key.ID {
		t.Fatalf("AuthenticateAPIKey = %+v %v", p, err)
	}
	if p, err := db.AuthenticateAPIKey(ctx, hash(9)); err != nil || p != nil {
		t.Fatalf("unknown hash = %+v %v", p, err)
	}
	keys, _ := db.ListAPIKeys(ctx, owner)
	if len(keys) != 1 || keys[0].LastUsedAt == "" {
		t.Fatalf("last use was not recorded: %+v", keys)
	}

	if _, err := db.Conn.Exec(`UPDATE api_keys SET expires_at = CURRENT_TIMESTAMP - interval '1 second' WHERE id = $1`, key.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := db.AuthenticateAPIKey(ctx, hash(1)); p != nil {
		t.Fatal("an expired key authenticated")
	}
	if keys, _ := db.ListAPIKeys(ctx, owner); keys[0].State != APIKeyExpired {
		t.Fatalf("state = %q, want expired", keys[0].State)
	}

	if ok, err := db.DeleteAPIKey(ctx, other, key.ID); ok || err != nil {
		t.Fatalf("another account deleted the key: %v %v", ok, err)
	}
	if ok, err := db.DeleteAPIKey(ctx, owner, key.ID); !ok || err != nil {
		t.Fatalf("DeleteAPIKey = %v %v", ok, err)
	}

	for i := 0; i < MaxAPIKeys; i++ {
		if _, err := db.CreateAPIKey(ctx, owner, "k", "crawl", time.Hour, hash(byte(10+i)), "osk_x"); err != nil {
			t.Fatalf("key %d: %v", i, err)
		}
	}
	if _, err := db.CreateAPIKey(ctx, owner, "k", "crawl", time.Hour, hash(99), "osk_x"); !errors.Is(err, ErrTooManyAPIKeys) {
		t.Fatalf("key over the cap = %v, want ErrTooManyAPIKeys", err)
	}

	if err := db.BumpTokenVersion(owner); err != nil {
		t.Fatal(err)
	}
	if p, _ := db.AuthenticateAPIKey(ctx, hash(10)); p != nil {
		t.Fatal("a key survived a token_version bump")
	}
	if keys, _ := db.ListAPIKeys(ctx, owner); keys[0].State != APIKeyDisabled {
		t.Fatalf("state = %q, want disabled", keys[0].State)
	}
}
