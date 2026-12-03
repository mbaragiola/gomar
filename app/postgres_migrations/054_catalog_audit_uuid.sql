-- Old integer keys have a stable UUIDv8 mapping within each record type.
CREATE FUNCTION gomar.legacy_record_uuid(record_type TEXT, old_id BIGINT) RETURNS UUID
LANGUAGE SQL IMMUTABLE STRICT PARALLEL SAFE SET search_path = pg_catalog AS $$
    SELECT (substr(hash, 1, 12) || '8' || substr(hash, 14, 3) || '8' || substr(hash, 18, 15))::uuid
    FROM (
        SELECT encode(sha256(convert_to('gomar/legacy-record/v1/' || record_type || '/' || old_id::text, 'UTF8')), 'hex') AS hash
    ) AS digest;
$$;

-- Copy the original key during the table rewrite without updating audit rows.
ALTER TABLE tenant_catalog_events
    ADD COLUMN legacy_id BIGINT GENERATED ALWAYS AS (id) STORED;
ALTER TABLE tenant_catalog_events
    ALTER COLUMN legacy_id DROP EXPRESSION,
    ALTER COLUMN id DROP IDENTITY;
ALTER TABLE tenant_catalog_events
    ALTER COLUMN id TYPE UUID USING gomar.legacy_record_uuid('tenant_catalog_events', id),
    ADD CONSTRAINT tenant_catalog_events_legacy_id_key UNIQUE (legacy_id);

ALTER TABLE admin_legal_entity_history
    ADD COLUMN legacy_id BIGINT GENERATED ALWAYS AS (id) STORED;
ALTER TABLE admin_legal_entity_history
    ALTER COLUMN legacy_id DROP EXPRESSION,
    ALTER COLUMN id DROP IDENTITY;
ALTER TABLE admin_legal_entity_history
    ALTER COLUMN id TYPE UUID USING gomar.legacy_record_uuid('admin_legal_entity_history', id),
    ADD CONSTRAINT admin_legal_entity_history_legacy_id_key UNIQUE (legacy_id);
