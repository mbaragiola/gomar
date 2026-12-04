ALTER TABLE mcp_read_tokens
    ADD COLUMN remote_client TEXT,
    ADD COLUMN remote_access_expires_at BIGINT,
    DROP CONSTRAINT mcp_read_tokens_check,
    ADD CONSTRAINT mcp_read_tokens_lifetime CHECK (
        expires_at > issued_at AND (
            (remote_client IS NULL AND remote_access_expires_at IS NULL AND expires_at <= issued_at + 900)
            OR
            (remote_client IS NOT NULL AND outlet_id IS NOT NULL AND remote_access_expires_at IS NOT NULL
                AND remote_access_expires_at > issued_at AND remote_access_expires_at <= expires_at)
        )
    );

CREATE TABLE mcp_remote_refresh_tokens (
    token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    access_record_id UUID NOT NULL REFERENCES mcp_read_tokens(record_id) ON DELETE CASCADE,
    expires_at BIGINT NOT NULL,
    used BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX mcp_remote_refresh_expiry ON mcp_remote_refresh_tokens(access_record_id, expires_at);
