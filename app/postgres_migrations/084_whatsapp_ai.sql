CREATE TABLE whatsapp_ai_budget (
    outlet uuid PRIMARY KEY REFERENCES outlets(record_id) ON DELETE CASCADE,
    cents bigint NOT NULL CHECK(cents BETWEEN 0 AND 100000000),
    revision bigint NOT NULL,
    author uuid NOT NULL REFERENCES users(record_id)
);
CREATE TABLE whatsapp_ai_calls (
    event text PRIMARY KEY,
    outlet uuid NOT NULL REFERENCES whatsapp_ai_budget(outlet) ON DELETE CASCADE,
    month text NOT NULL,
    chat bytea NOT NULL,
    nanos bigint NOT NULL CHECK(nanos > 0),
    pending boolean NOT NULL DEFAULT true
);
CREATE INDEX whatsapp_ai_month ON whatsapp_ai_calls(outlet,month,chat);
