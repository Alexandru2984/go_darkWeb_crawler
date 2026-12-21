-- Personal API keys for scripts and integrations.
--
-- Only the SHA-256 of a key is stored. Keys are 256-bit random values, so a
-- fast hash is enough: there is nothing to brute-force that a slow KDF would
-- protect, and every API request has to resolve its key with one index lookup.
--
-- prefix is the key's first characters, kept so a user can tell keys apart in
-- the list. It carries 48 of the key's 256 bits.
--
-- token_version is the owner's users.token_version when the key was created.
-- A key only authenticates while the two match, so every event that bumps the
-- version (password change or reset, two-factor change, "sign out everywhere")
-- disables the account's keys along with its sessions.
CREATE TABLE IF NOT EXISTS api_keys (
    id            SERIAL PRIMARY KEY,
    user_id       INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name          VARCHAR(60) NOT NULL CHECK (char_length(btrim(name)) > 0),
    token_hash    BYTEA NOT NULL CHECK (octet_length(token_hash) = 32),
    prefix        VARCHAR(16) NOT NULL,
    scope         VARCHAR(10) NOT NULL CHECK (scope IN ('read', 'crawl')),
    token_version INT NOT NULL,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at    TIMESTAMP NOT NULL,
    last_used_at  TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_token_hash ON api_keys(token_hash);
CREATE INDEX IF NOT EXISTS idx_api_keys_user ON api_keys(user_id);
