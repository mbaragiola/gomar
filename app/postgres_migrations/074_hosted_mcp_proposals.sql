ALTER TABLE mcp_read_tokens
    ADD COLUMN remote_can_propose BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN remote_access_can_propose BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CHECK (NOT remote_can_propose OR remote_client IS NOT NULL),
    ADD CHECK (NOT remote_access_can_propose OR remote_can_propose);

ALTER TABLE mcp_wiki_proposal_tokens
    ADD COLUMN remote_access_record_id UUID,
    ADD CHECK (remote_access_record_id IS NULL OR purpose IN ('document_draft', 'stock_receipt'));
CREATE UNIQUE INDEX mcp_proposal_tokens_remote_purpose
    ON mcp_wiki_proposal_tokens(remote_access_record_id, purpose);
