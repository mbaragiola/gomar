-- PostgreSQL 16 has no built-in UUIDv7. This default covers SQL import and
-- provisioning callers. The Go application can also supply its own UUIDv7.
CREATE FUNCTION gomar.new_record_uuid() RETURNS UUID
LANGUAGE SQL VOLATILE SET search_path = pg_catalog AS $$
    SELECT (lpad(to_hex(floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint), 12, '0')
        || '7' || substr(random_hex, 14))::uuid
    FROM (SELECT replace(gen_random_uuid()::text, '-', '') AS random_hex) AS entropy;
$$;

ALTER TABLE users
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('users', id)) STORED;
ALTER TABLE users ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE users
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT users_record_id_key UNIQUE (record_id),
    ADD CONSTRAINT users_record_id_legacy_key UNIQUE (record_id, id);

ALTER TABLE entities
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('entities', id)) STORED;
ALTER TABLE entities ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE entities
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT entities_record_id_key UNIQUE (record_id);

ALTER TABLE outlets
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('outlets', id)) STORED;
ALTER TABLE outlets ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE outlets
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT outlets_record_id_key UNIQUE (record_id);

ALTER TABLE memberships
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('memberships', id)) STORED;
ALTER TABLE memberships ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE memberships
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT memberships_record_id_key UNIQUE (record_id);
