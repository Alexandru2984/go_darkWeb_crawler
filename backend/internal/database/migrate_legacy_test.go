package database

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	pgdriver "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// TestReconcileLegacySchema rebuilds the shape of the original production
// database — a VARCHAR(255) title, a GENERATED search_vector, a duplicate GIN
// index and rows parked by the storage defect — and proves 000013 repairs it
// without losing the stored search data.
func TestReconcileLegacySchema(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set — skipping postgres integration test")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	lockSharedTestDatabase(t, db)

	newMigrator := func() *migrate.Migrate {
		src, err := iofs.New(migrationsFS, "migrations")
		if err != nil {
			t.Fatalf("iofs.New: %v", err)
		}
		driver, err := pgdriver.WithInstance(db, &pgdriver.Config{})
		if err != nil {
			t.Fatalf("pgdriver.WithInstance: %v", err)
		}
		m, err := migrate.NewWithInstance("iofs", src, "postgres", driver)
		if err != nil {
			t.Fatalf("NewWithInstance: %v", err)
		}
		return m
	}
	// Whatever happens, leave the shared database fully migrated for the next
	// fixture that takes the lock.
	t.Cleanup(func() {
		if t.Failed() {
			// A failed step can leave the version dirty; the whole migration
			// ran in one transaction, so the recorded version is accurate.
			_, _ = db.Exec(`UPDATE schema_migrations SET dirty = FALSE`)
		}
		if err := runMigrations(db); err != nil {
			t.Errorf("restore schema: %v", err)
		}
	})

	if err := runMigrations(db); err != nil {
		t.Fatalf("runMigrations: %v", err)
	}
	if err := newMigrator().Migrate(12); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate down to 12: %v", err)
	}

	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", strings.SplitN(strings.TrimSpace(query), "\n", 2)[0], err)
		}
	}
	mustExec(`DELETE FROM users WHERE email = 'legacy-schema@test.invalid'`)
	mustExec(`ALTER TABLE nodes DROP COLUMN search_vector`)
	mustExec(`ALTER TABLE nodes ALTER COLUMN title TYPE VARCHAR(255)`)
	mustExec(`ALTER TABLE nodes ADD COLUMN search_vector tsvector GENERATED ALWAYS AS
		(to_tsvector('english', (COALESCE(title, ''::character varying)::text || ' ' || COALESCE(content, '')))) STORED`)
	mustExec(`CREATE INDEX idx_nodes_search_vector ON nodes USING gin (search_vector)`)
	mustExec(`CREATE INDEX idx_search_vector ON nodes USING gin (search_vector)`)
	mustExec(`CREATE INDEX idx_nodes_queue ON nodes (processing_status, next_crawl_at, discovered_at)`)

	var uid int
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, is_verified)
		VALUES ('legacy-schema@test.invalid', 'x', TRUE) RETURNING id`).Scan(&uid); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	const parked = "http://parked.example.onion/"
	const indexed = "http://indexed.example.onion/"
	mustExec(`INSERT INTO nodes (url, host, title, content, processing_status, last_failure_code, retry_count, next_crawl_at, user_id)
		VALUES ($1, 'parked.example.onion', NULL, NULL, 'failed', 'storage', 10, CURRENT_TIMESTAMP + INTERVAL '30 days', $3),
		       ($2, 'indexed.example.onion', 'Lantern archive', 'quiet harbour notes', 'completed', '', 0, CURRENT_TIMESTAMP, $3)`,
		parked, indexed, uid)

	if err := newMigrator().Migrate(13); err != nil {
		t.Fatalf("migrate to 13: %v", err)
	}

	var titleType, generated string
	if err := db.QueryRow(`SELECT data_type FROM information_schema.columns
		WHERE table_name = 'nodes' AND column_name = 'title'`).Scan(&titleType); err != nil {
		t.Fatalf("read title type: %v", err)
	}
	if titleType != "text" {
		t.Errorf("title type = %q, want text", titleType)
	}
	if err := db.QueryRow(`SELECT attgenerated::text FROM pg_attribute
		WHERE attrelid = 'nodes'::regclass AND attname = 'search_vector'`).Scan(&generated); err != nil {
		t.Fatalf("read search_vector: %v", err)
	}
	if generated != "" {
		t.Errorf("search_vector is still generated (%q)", generated)
	}
	for _, index := range []string{"idx_search_vector", "idx_nodes_queue"} {
		var present bool
		if err := db.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, index).Scan(&present); err != nil {
			t.Fatalf("check %s: %v", index, err)
		}
		if present {
			t.Errorf("legacy index %s survived", index)
		}
	}
	var keptIndex bool
	if err := db.QueryRow(`SELECT to_regclass('idx_nodes_search_vector') IS NOT NULL`).Scan(&keptIndex); err != nil || !keptIndex {
		t.Errorf("idx_nodes_search_vector must remain (err=%v)", err)
	}

	// Stored vectors survive the conversion, and the trigger keeps them current.
	var hits int
	if err := db.QueryRow(`SELECT count(*) FROM nodes WHERE user_id = $1
		AND search_vector @@ plainto_tsquery('english', 'harbour')`, uid).Scan(&hits); err != nil || hits != 1 {
		t.Errorf("existing search vector lost: hits=%d err=%v", hits, err)
	}
	longTitle := strings.Repeat("t", 400)
	mustExec(`UPDATE nodes SET title = $1, content = 'brand new lighthouse text' WHERE url = $2 AND user_id = $3`, longTitle, indexed, uid)
	if err := db.QueryRow(`SELECT count(*) FROM nodes WHERE user_id = $1
		AND search_vector @@ plainto_tsquery('english', 'lighthouse')`, uid).Scan(&hits); err != nil || hits != 1 {
		t.Errorf("trigger did not refresh the search vector: hits=%d err=%v", hits, err)
	}

	var status, code string
	var retries int
	var due bool
	if err := db.QueryRow(`SELECT processing_status, last_failure_code, retry_count, next_crawl_at <= CURRENT_TIMESTAMP
		FROM nodes WHERE url = $1 AND user_id = $2`, parked, uid).Scan(&status, &code, &retries, &due); err != nil {
		t.Fatalf("read parked row: %v", err)
	}
	if status != "pending" || code != "" || retries != 0 || !due {
		t.Errorf("parked row = (%s, %q, %d, due=%v), want requeued now", status, code, retries, due)
	}

	// The down migration keeps the normalized schema instead of recreating
	// the defect, and the previous release must still run against it.
	if err := newMigrator().Migrate(12); err != nil {
		t.Fatalf("migrate back to 12: %v", err)
	}
	if err := db.QueryRow(`SELECT data_type FROM information_schema.columns
		WHERE table_name = 'nodes' AND column_name = 'title'`).Scan(&titleType); err != nil || titleType != "text" {
		t.Errorf("down migration changed title type to %q (err=%v)", titleType, err)
	}
	mustExec(`DELETE FROM users WHERE id = $1`, uid)
}
