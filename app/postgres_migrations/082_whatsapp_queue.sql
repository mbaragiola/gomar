CREATE TABLE whatsapp_queue (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_key bytea UNIQUE NOT NULL,
    number_key bytea NOT NULL,
    chat_key bytea NOT NULL,
    outlet uuid NOT NULL REFERENCES outlets(record_id) ON DELETE CASCADE,
    payload bytea NOT NULL,
    queued bigint NOT NULL,
    expires bigint NOT NULL,
    available bigint NOT NULL DEFAULT 0,
    attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX whatsapp_queue_order ON whatsapp_queue(number_key,chat_key,id);
CREATE INDEX whatsapp_queue_expiry ON whatsapp_queue(expires);
