-- Revocations must survive backend restarts and be shared by all instances.
CREATE TABLE IF NOT EXISTS revoked_sessions (
    token_id TEXT PRIMARY KEY,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_revoked_sessions_expiry ON revoked_sessions(expires_at);
