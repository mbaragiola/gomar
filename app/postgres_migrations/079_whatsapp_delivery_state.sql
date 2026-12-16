-- Track chat state versions for same-second handoff safety and recoverable in-progress event leases.
ALTER TABLE whatsapp_chats
    ADD COLUMN state_version bigint NOT NULL DEFAULT 0;

ALTER TABLE whatsapp_events
    ADD COLUMN state text NOT NULL DEFAULT 'completed' CHECK (state IN ('processing', 'completed')),
    ADD COLUMN claim_token text NOT NULL DEFAULT '',
    ADD COLUMN lease_until bigint NOT NULL DEFAULT 0;
