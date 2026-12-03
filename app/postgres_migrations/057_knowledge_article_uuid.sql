ALTER TABLE mcp_wiki_edit_proposals
    DROP CONSTRAINT mcp_wiki_edit_proposals_article_id_article_version_fkey;
ALTER TABLE mcp_wiki_proposals
    DROP CONSTRAINT mcp_wiki_proposals_article_id_fkey;
ALTER TABLE knowledge_article_versions
    DROP CONSTRAINT knowledge_article_versions_article_id_fkey;

-- Keep the numeric identity for existing API clients that still use it.
ALTER TABLE knowledge_articles RENAME COLUMN id TO legacy_id;
ALTER TABLE knowledge_articles
    ADD COLUMN id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('knowledge_articles', legacy_id)) STORED;
ALTER TABLE knowledge_articles
    ALTER COLUMN id DROP EXPRESSION,
    ALTER COLUMN id SET NOT NULL,
    DROP CONSTRAINT knowledge_articles_pkey,
    ADD CONSTRAINT knowledge_articles_pkey PRIMARY KEY (id),
    ADD CONSTRAINT knowledge_articles_legacy_id_key UNIQUE (legacy_id);

ALTER TABLE knowledge_article_versions
    ALTER COLUMN article_id TYPE UUID USING gomar.legacy_record_uuid('knowledge_articles', article_id),
    ADD CONSTRAINT knowledge_article_versions_article_id_fkey
        FOREIGN KEY (article_id) REFERENCES knowledge_articles(id) ON DELETE RESTRICT;
ALTER TABLE mcp_wiki_proposals
    ALTER COLUMN article_id TYPE UUID USING gomar.legacy_record_uuid('knowledge_articles', article_id),
    ADD CONSTRAINT mcp_wiki_proposals_article_id_fkey
        FOREIGN KEY (article_id) REFERENCES knowledge_articles(id) ON DELETE RESTRICT;
ALTER TABLE mcp_wiki_edit_proposals
    ALTER COLUMN article_id TYPE UUID USING gomar.legacy_record_uuid('knowledge_articles', article_id),
    ADD CONSTRAINT mcp_wiki_edit_proposals_article_id_article_version_fkey
        FOREIGN KEY (article_id, article_version) REFERENCES knowledge_article_versions(article_id, version) MATCH FULL ON DELETE RESTRICT;

-- Existing timestamps are UTC RFC3339 with optional fractional seconds.
DROP INDEX knowledge_articles_outlet_recent;
CREATE INDEX knowledge_articles_outlet_recent
    ON knowledge_articles(outlet_id, rtrim(created_at, 'Z') DESC, legacy_id DESC);
