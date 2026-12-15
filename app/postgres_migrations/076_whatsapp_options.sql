CREATE TABLE whatsapp_options (
    outlet_record_id UUID PRIMARY KEY REFERENCES outlets(record_id),
    revision BIGINT NOT NULL CHECK (revision > 0),
    share_pdf BOOLEAN NOT NULL,
    contacts JSONB NOT NULL CHECK (jsonb_typeof(contacts)='array' AND jsonb_array_length(contacts)<=8)
);
