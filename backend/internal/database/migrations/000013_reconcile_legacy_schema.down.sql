-- 000013 only normalizes legacy databases to the schema 000001 already defines.
-- Reversing it would restore a known defect (titles over 255 characters and a
-- duplicated 155 MB index), and the previous release works unchanged with TEXT
-- titles and a trigger-maintained search vector. Rolling back therefore keeps
-- the normalized schema; requeued rows are simply crawled again.
SELECT 1;
