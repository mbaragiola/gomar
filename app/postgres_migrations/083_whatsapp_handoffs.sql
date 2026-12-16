-- Restrict thread matching to the last four digits and request time.
CREATE TABLE whatsapp_handoffs (
    id uuid PRIMARY KEY,
    outlet uuid NOT NULL REFERENCES outlets(record_id) ON DELETE CASCADE,
    chat_key bytea NOT NULL,
    suffix text NOT NULL CHECK (suffix ~ '^[0-9]{0,4}$'),
    requested bigint NOT NULL,
    assigned uuid REFERENCES users(record_id),
    answered bigint,
    closed bigint,
    closed_by uuid REFERENCES users(record_id),
    revision bigint NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX whatsapp_one_open ON whatsapp_handoffs(chat_key) WHERE closed IS NULL;
CREATE INDEX whatsapp_handoff_age ON whatsapp_handoffs(requested);
