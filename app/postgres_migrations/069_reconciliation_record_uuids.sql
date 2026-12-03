ALTER TABLE reconciliation_read_runs ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('reconciliation_read_runs',id)) STORED;
ALTER TABLE reconciliation_read_runs ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE reconciliation_read_runs
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT reconciliation_runs_record_legacy_key UNIQUE(record_id,id);

CREATE FUNCTION gomar.fill_reconciliation_run_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.run_id IS NOT NULL AND NEW.run_record_id IS NULL THEN
        SELECT r.record_id INTO NEW.run_record_id FROM gomar.reconciliation_read_runs r WHERE r.id=NEW.run_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
    direct_reference BOOLEAN;
BEGIN
    FOR relation,direct_reference IN VALUES
        ('reconciliation_read_outlets',TRUE),('reconciliation_read_sources',TRUE),
        ('reconciliation_detail_rows',FALSE),('reconciliation_detail_groups',TRUE),
        ('reconciliation_detail_events',TRUE),('reconciliation_detail_members',FALSE),
        ('reconciliation_native_v1_runs',TRUE),('reconciliation_review_decisions',TRUE),
        ('mcp_reconciliation_draft_proposals',TRUE)
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN run_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''reconciliation_read_runs'',run_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN run_record_id DROP EXPRESSION', relation);
        IF relation='mcp_reconciliation_draft_proposals' THEN
            EXECUTE format('ALTER TABLE %I ADD CONSTRAINT run_record_nullness
                CHECK ((run_record_id IS NULL)=(run_id IS NULL))', relation);
        ELSE
            EXECUTE format('ALTER TABLE %I ALTER COLUMN run_record_id SET NOT NULL', relation);
        END IF;
        IF direct_reference THEN
            EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I, ADD CONSTRAINT run_record_id_fkey
                FOREIGN KEY(run_record_id,run_id) REFERENCES gomar.reconciliation_read_runs(record_id,id) ON DELETE %s',
                relation,relation || '_run_id_fkey',CASE WHEN relation='mcp_reconciliation_draft_proposals' THEN 'RESTRICT' ELSE 'NO ACTION' END);
        END IF;
        EXECUTE format('CREATE TRIGGER fill_reconciliation_run_record_id BEFORE INSERT OR UPDATE OF run_id,run_record_id ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_reconciliation_run_record_id()', relation);
    END LOOP;
END;
$$;

ALTER TABLE reconciliation_read_runs
    DROP CONSTRAINT reconciliation_read_runs_pkey,
    ADD CONSTRAINT reconciliation_read_runs_legacy_key UNIQUE(id),
    ADD CONSTRAINT reconciliation_read_runs_pkey PRIMARY KEY(record_id);

DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY['reconciliation_read_sources','reconciliation_detail_rows','reconciliation_review_decisions']
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%s,id)) STORED', relation,
            CASE WHEN relation='reconciliation_detail_rows' THEN '''reconciliation_detail_rows/'' || run_id::text' ELSE quote_literal(relation) END);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id SET NOT NULL,
            ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid()', relation);
    END LOOP;
END;
$$;

ALTER TABLE reconciliation_detail_rows DROP CONSTRAINT reconciliation_detail_rows_run_id_outlet_id_fkey,
    DROP CONSTRAINT reconciliation_detail_rows_run_id_source_id_fkey;
ALTER TABLE reconciliation_detail_members DROP CONSTRAINT reconciliation_detail_members_run_id_group_ordinal_fkey,
    DROP CONSTRAINT reconciliation_detail_members_run_id_row_id_fkey;
ALTER TABLE reconciliation_review_decisions DROP CONSTRAINT reconciliation_review_decisio_run_id_group_ordinal_cash_fl_fkey,
    DROP CONSTRAINT reconciliation_review_decisio_run_id_group_ordinal_payment_fkey;

ALTER TABLE reconciliation_read_outlets DROP CONSTRAINT reconciliation_read_outlets_pkey,
    ADD CONSTRAINT reconciliation_read_outlets_pkey PRIMARY KEY(run_record_id,outlet_id),
    ADD CONSTRAINT reconciliation_read_outlets_legacy_key UNIQUE(run_id,outlet_id),
    ADD CONSTRAINT reconciliation_read_outlets_pair_key UNIQUE(run_record_id,outlet_id,run_id);
ALTER TABLE reconciliation_read_sources DROP CONSTRAINT reconciliation_read_sources_pkey,
    ADD CONSTRAINT reconciliation_read_sources_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT reconciliation_read_sources_legacy_key UNIQUE(id),
    ADD CONSTRAINT reconciliation_read_sources_pair_key UNIQUE(run_record_id,record_id,run_id,id);
ALTER TABLE reconciliation_detail_groups DROP CONSTRAINT reconciliation_detail_groups_pkey,
    ADD CONSTRAINT reconciliation_detail_groups_pkey PRIMARY KEY(run_record_id,ordinal),
    ADD CONSTRAINT reconciliation_detail_groups_legacy_key UNIQUE(run_id,ordinal),
    ADD CONSTRAINT reconciliation_detail_groups_pair_key UNIQUE(run_record_id,ordinal,run_id);
ALTER TABLE reconciliation_detail_events DROP CONSTRAINT reconciliation_detail_events_pkey,
    ADD CONSTRAINT reconciliation_detail_events_pkey PRIMARY KEY(run_record_id,ordinal),
    ADD CONSTRAINT reconciliation_detail_events_legacy_key UNIQUE(run_id,ordinal);
ALTER TABLE reconciliation_native_v1_runs DROP CONSTRAINT reconciliation_native_v1_runs_pkey,
    ADD CONSTRAINT reconciliation_native_v1_runs_pkey PRIMARY KEY(run_record_id),
    ADD CONSTRAINT reconciliation_native_v1_runs_legacy_key UNIQUE(run_id);

ALTER TABLE reconciliation_detail_rows ADD COLUMN source_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('reconciliation_read_sources',source_id)) STORED;
ALTER TABLE reconciliation_detail_rows ALTER COLUMN source_record_id DROP EXPRESSION;
ALTER TABLE reconciliation_detail_rows
    ALTER COLUMN source_record_id SET NOT NULL,
    DROP CONSTRAINT reconciliation_detail_rows_pkey,
    ADD CONSTRAINT reconciliation_detail_rows_pkey PRIMARY KEY(run_record_id,record_id),
    ADD CONSTRAINT reconciliation_detail_rows_legacy_key UNIQUE(run_id,id),
    ADD CONSTRAINT reconciliation_detail_rows_pair_key UNIQUE(run_record_id,record_id,run_id,id),
    ADD CONSTRAINT reconciliation_rows_source_record_fkey FOREIGN KEY(run_record_id,source_record_id,run_id,source_id)
        REFERENCES reconciliation_read_sources(run_record_id,record_id,run_id,id),
    ADD CONSTRAINT reconciliation_rows_outlet_record_fkey FOREIGN KEY(run_record_id,outlet_id,run_id)
        REFERENCES reconciliation_read_outlets(run_record_id,outlet_id,run_id);

ALTER TABLE reconciliation_detail_members ADD COLUMN row_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('reconciliation_detail_rows/' || run_id::text,row_id)) STORED;
ALTER TABLE reconciliation_detail_members ALTER COLUMN row_record_id DROP EXPRESSION;
ALTER TABLE reconciliation_detail_members
    ALTER COLUMN row_record_id SET NOT NULL,
    DROP CONSTRAINT reconciliation_detail_members_pkey,
    ADD CONSTRAINT reconciliation_detail_members_pkey PRIMARY KEY(run_record_id,group_ordinal,row_record_id),
    ADD CONSTRAINT reconciliation_detail_members_legacy_key UNIQUE(run_id,group_ordinal,row_id),
    ADD CONSTRAINT reconciliation_detail_members_pair_key UNIQUE(run_record_id,group_ordinal,row_record_id,run_id,row_id),
    ADD CONSTRAINT reconciliation_members_group_record_fkey FOREIGN KEY(run_record_id,group_ordinal,run_id)
        REFERENCES reconciliation_detail_groups(run_record_id,ordinal,run_id),
    ADD CONSTRAINT reconciliation_members_row_record_fkey FOREIGN KEY(run_record_id,row_record_id,run_id,row_id)
        REFERENCES reconciliation_detail_rows(run_record_id,record_id,run_id,id);

ALTER TABLE reconciliation_review_decisions
    ADD COLUMN payment_row_record_id UUID GENERATED ALWAYS AS
        (gomar.legacy_record_uuid('reconciliation_detail_rows/' || run_id::text,payment_row_id)) STORED,
    ADD COLUMN cash_flow_row_record_id UUID GENERATED ALWAYS AS
        (gomar.legacy_record_uuid('reconciliation_detail_rows/' || run_id::text,cash_flow_row_id)) STORED;
ALTER TABLE reconciliation_review_decisions
    ALTER COLUMN payment_row_record_id DROP EXPRESSION, ALTER COLUMN cash_flow_row_record_id DROP EXPRESSION;
ALTER TABLE reconciliation_review_decisions
    ALTER COLUMN payment_row_record_id SET NOT NULL,
    ALTER COLUMN cash_flow_row_record_id SET NOT NULL,
    DROP CONSTRAINT reconciliation_review_decisions_pkey,
    ADD CONSTRAINT reconciliation_review_decisions_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT reconciliation_review_decisions_legacy_key UNIQUE(id),
    ADD CONSTRAINT reconciliation_review_payment_row_record_fkey FOREIGN KEY(run_record_id,group_ordinal,payment_row_record_id,run_id,payment_row_id)
        REFERENCES reconciliation_detail_members(run_record_id,group_ordinal,row_record_id,run_id,row_id),
    ADD CONSTRAINT reconciliation_review_cash_row_record_fkey FOREIGN KEY(run_record_id,group_ordinal,cash_flow_row_record_id,run_id,cash_flow_row_id)
        REFERENCES reconciliation_detail_members(run_record_id,group_ordinal,row_record_id,run_id,row_id);

CREATE FUNCTION gomar.fill_reconciliation_source_and_row_ids() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_TABLE_NAME='reconciliation_detail_rows' THEN
        IF NEW.source_record_id IS NULL THEN
            SELECT s.record_id INTO NEW.source_record_id FROM gomar.reconciliation_read_sources s
            WHERE s.run_id=NEW.run_id AND s.id=NEW.source_id;
        END IF;
    ELSIF TG_TABLE_NAME='reconciliation_detail_members' THEN
        IF NEW.row_record_id IS NULL THEN
            SELECT r.record_id INTO NEW.row_record_id FROM gomar.reconciliation_detail_rows r
            WHERE r.run_id=NEW.run_id AND r.id=NEW.row_id;
        END IF;
    ELSE
        IF NEW.payment_row_record_id IS NULL THEN
            SELECT r.record_id INTO NEW.payment_row_record_id FROM gomar.reconciliation_detail_rows r
            WHERE r.run_id=NEW.run_id AND r.id=NEW.payment_row_id;
        END IF;
        IF NEW.cash_flow_row_record_id IS NULL THEN
            SELECT r.record_id INTO NEW.cash_flow_row_record_id FROM gomar.reconciliation_detail_rows r
            WHERE r.run_id=NEW.run_id AND r.id=NEW.cash_flow_row_id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fill_reconciliation_source_and_row_ids BEFORE INSERT ON reconciliation_detail_rows
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_reconciliation_source_and_row_ids();
CREATE TRIGGER fill_reconciliation_source_and_row_ids BEFORE INSERT ON reconciliation_detail_members
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_reconciliation_source_and_row_ids();
CREATE TRIGGER fill_reconciliation_source_and_row_ids BEFORE INSERT ON reconciliation_review_decisions
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_reconciliation_source_and_row_ids();
