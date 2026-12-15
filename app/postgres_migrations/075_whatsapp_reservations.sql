-- Keys are scoped HMACs. Never store chat transcripts or WhatsApp addresses.
CREATE TABLE whatsapp_chats (
    chat_key bytea PRIMARY KEY CHECK (octet_length(chat_key)=32),
    human boolean NOT NULL DEFAULT false,
    resumed_at bigint NOT NULL DEFAULT 0,
    last_message bigint NOT NULL DEFAULT 0,
    selection text NOT NULL DEFAULT ''
);
CREATE TABLE whatsapp_events (
    event_key bytea PRIMARY KEY CHECK (octet_length(event_key)=32),
    sent_at bigint NOT NULL
);
CREATE INDEX whatsapp_events_age ON whatsapp_events(sent_at);
CREATE INDEX whatsapp_chats_age ON whatsapp_chats(last_message);
