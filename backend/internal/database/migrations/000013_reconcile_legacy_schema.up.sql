-- Bring databases created before golang-migrate was adopted in line with the
-- schema 000001 defines, and requeue the crawls a scraper defect lost.
--
-- 000001 was written to be idempotent so that adopting migrations on the
-- original production database would be a no-op. CREATE TABLE IF NOT EXISTS
-- also meant that database kept its older column definitions. Three of those
-- differences matter, and every statement below is a no-op on a database that
-- was built from the migrations.

-- search_vector: legacy databases hold it as a GENERATED column. Turning it into
-- an ordinary column keeps every stored value; the nodes_search_vector_trigger
-- installed by 000001 maintains it from here on, as it already does elsewhere.
-- The generation expression also depends on title, so it must go first.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_attribute
     WHERE attrelid = 'nodes'::regclass
       AND attname = 'search_vector'
       AND attgenerated = 's'
       AND NOT attisdropped
  ) THEN
    ALTER TABLE nodes ALTER COLUMN search_vector DROP EXPRESSION;
  END IF;
END $$;

-- title: TEXT in 000001 but VARCHAR(255) on legacy databases, where any page
-- whose title ran past 255 characters failed to store. VARCHAR to TEXT is
-- binary compatible, so this neither rewrites the table nor rebuilds indexes.
ALTER TABLE nodes ALTER COLUMN title TYPE TEXT;

-- Replacing the trigger function (same body as 000001) invalidates PL/pgSQL
-- plans that sessions cached while title was VARCHAR. Without it, the first
-- nodes write on such a connection fails with "type of parameter does not
-- match that when preparing the plan".
CREATE OR REPLACE FUNCTION nodes_search_vector_update() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'INSERT'
     OR NEW.title   IS DISTINCT FROM OLD.title
     OR NEW.content IS DISTINCT FROM OLD.content THEN
    NEW.search_vector := to_tsvector('english',
      COALESCE(NEW.title, '') || ' ' || COALESCE(NEW.content, ''));
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Legacy databases carry a second GIN index identical to
-- idx_nodes_search_vector (about 155 MB in production, never scanned) and an
-- unused queue index that idx_nodes_status already covers. Both only cost
-- write amplification on every stored crawl.
DROP INDEX IF EXISTS idx_search_vector;
DROP INDEX IF EXISTS idx_nodes_queue;

-- Rows parked by the storage defect fixed alongside this migration: invalid
-- UTF-8 from undeclared legacy encodings and titles longer than the old column.
-- They failed through no fault of the site, so they go back to the queue at
-- once instead of waiting out the thirty-day failure backoff. Paused accounts
-- stay paused: the scheduler skips their rows whatever their status.
UPDATE nodes
   SET processing_status = 'pending',
       retry_count = 0,
       next_crawl_at = CURRENT_TIMESTAMP,
       last_failure_code = ''
 WHERE processing_status = 'failed'
   AND last_failure_code = 'storage';
