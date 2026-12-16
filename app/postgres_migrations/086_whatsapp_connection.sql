CREATE TABLE whatsapp_connection (
    outlet uuid PRIMARY KEY REFERENCES outlets(record_id) ON DELETE CASCADE,
    binding bytea UNIQUE,
    phase text NOT NULL CHECK(phase IN ('review','cancel','test','active','pause')),
    changed bigint NOT NULL,
    code text NOT NULL DEFAULT '',
    attempt bytea,
    chat bytea,
    echoed boolean NOT NULL DEFAULT false,
    silent boolean NOT NULL DEFAULT false,
    author uuid NOT NULL REFERENCES users(record_id)
);
