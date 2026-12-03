ALTER TABLE reservation_customers ALTER COLUMN id DROP DEFAULT;

-- The claim sequence preserves retry order even if the system clock moves.
ALTER TABLE ocr_consent_events RENAME COLUMN id TO claim_sequence;
ALTER TABLE ocr_consent_events
    ADD COLUMN id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('ocr_consent_events', claim_sequence)) STORED;
ALTER TABLE ocr_consent_events
    ALTER COLUMN id DROP EXPRESSION,
    ALTER COLUMN id SET NOT NULL,
    DROP CONSTRAINT ocr_consent_events_pkey,
    ADD CONSTRAINT ocr_consent_events_pkey PRIMARY KEY (id),
    ADD CONSTRAINT ocr_consent_events_claim_sequence_key UNIQUE (claim_sequence);
CREATE INDEX ocr_consent_events_latest_claim ON ocr_consent_events(operation_id,claim_sequence DESC);
