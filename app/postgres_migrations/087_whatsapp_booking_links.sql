ALTER TABLE whatsapp_chats ADD COLUMN opted_out_at bigint NOT NULL DEFAULT 0;
CREATE TABLE whatsapp_booking_links (
    reservation uuid PRIMARY KEY REFERENCES reservation_requests(id) ON DELETE CASCADE,
    binding bytea NOT NULL,
    chat bytea NOT NULL,
    recipient bytea NOT NULL,
    inbound bigint NOT NULL,
    revision bigint NOT NULL DEFAULT 0,
    expires bigint NOT NULL,
    decision text CHECK (decision IN ('confirmed','cancelled')),
    attempt bytea
);
CREATE INDEX whatsapp_booking_chat ON whatsapp_booking_links(chat);
CREATE INDEX whatsapp_booking_expiry ON whatsapp_booking_links(expires);
