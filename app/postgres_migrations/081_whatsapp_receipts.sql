CREATE TABLE whatsapp_receipts (
    attempt bytea PRIMARY KEY CHECK (octet_length(attempt)=32),
    outlet uuid NOT NULL REFERENCES outlets(record_id) ON DELETE CASCADE,
    recipient bytea NOT NULL CHECK (octet_length(recipient)=32),
    message_key bytea CHECK (octet_length(message_key)=32),
    started bigint NOT NULL,
    state text NOT NULL DEFAULT 'unknown' CHECK (state IN ('unknown','accepted','failed','delivered','read'))
);
CREATE INDEX whatsapp_receipts_age ON whatsapp_receipts(started);
CREATE INDEX whatsapp_receipts_outlet ON whatsapp_receipts(outlet,started);
CREATE INDEX whatsapp_receipts_message ON whatsapp_receipts(message_key);
