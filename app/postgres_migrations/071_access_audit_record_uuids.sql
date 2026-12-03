DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY['access_events','organization_employee_events']
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%L,id)) STORED', relation,relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id SET NOT NULL,
            ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(), DROP CONSTRAINT %I,
            ADD CONSTRAINT %I UNIQUE(id), ADD CONSTRAINT %I PRIMARY KEY(record_id)',
            relation,relation || '_pkey',relation || '_legacy_key',relation || '_pkey');
    END LOOP;
END;
$$;
