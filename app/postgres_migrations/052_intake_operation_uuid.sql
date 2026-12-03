ALTER TABLE ocr_consent_events
    DROP CONSTRAINT ocr_consent_events_operation_id_fkey;

ALTER TABLE intake_operations
    DROP CONSTRAINT intake_operations_id_check,
    DROP CONSTRAINT intake_operations_check,
    ALTER COLUMN id TYPE UUID USING id::uuid,
    ADD CONSTRAINT intake_operations_storage_name_check
        CHECK (storage_name IS NULL OR storage_name = 'intake-' || id::text);

ALTER TABLE ocr_consent_events
    ALTER COLUMN operation_id TYPE UUID USING operation_id::uuid,
    ADD CONSTRAINT ocr_consent_events_operation_id_fkey
        FOREIGN KEY (operation_id) REFERENCES intake_operations(id);
