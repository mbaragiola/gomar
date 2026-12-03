ALTER TABLE admin_outlet_history
    ADD COLUMN legacy_id BIGINT GENERATED ALWAYS AS (id) STORED;
ALTER TABLE admin_outlet_history
    ALTER COLUMN legacy_id DROP EXPRESSION,
    ALTER COLUMN id DROP IDENTITY;
ALTER TABLE admin_outlet_history
    ALTER COLUMN id TYPE UUID USING gomar.legacy_record_uuid('admin_outlet_history', id),
    ADD CONSTRAINT admin_outlet_history_legacy_id_key UNIQUE (legacy_id);

ALTER TABLE admin_supplier_history
    ADD COLUMN legacy_id BIGINT GENERATED ALWAYS AS (id) STORED;
ALTER TABLE admin_supplier_history
    ALTER COLUMN legacy_id DROP EXPRESSION,
    ALTER COLUMN id DROP IDENTITY;
ALTER TABLE admin_supplier_history
    ALTER COLUMN id TYPE UUID USING gomar.legacy_record_uuid('admin_supplier_history', id),
    ADD CONSTRAINT admin_supplier_history_legacy_id_key UNIQUE (legacy_id);

DROP INDEX admin_outlet_history_item;
CREATE INDEX admin_outlet_history_item ON admin_outlet_history(outlet_id, occurred_at, legacy_id, id);
DROP INDEX admin_supplier_history_item;
CREATE INDEX admin_supplier_history_item ON admin_supplier_history(supplier_id, occurred_at, legacy_id, id);
