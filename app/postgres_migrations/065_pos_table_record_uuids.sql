ALTER TABLE pos_table_checks ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('pos_table_checks', id)) STORED;
ALTER TABLE pos_table_checks ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE pos_table_checks
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT pos_table_checks_pkey,
    ADD CONSTRAINT pos_table_checks_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT pos_table_checks_legacy_key UNIQUE(id),
    ADD CONSTRAINT pos_table_checks_record_outlet_key UNIQUE(record_id,outlet_id,id),
    ADD CONSTRAINT pos_table_checks_record_tab_key UNIQUE(record_id,outlet_id,table_number,id);

CREATE FUNCTION gomar.fill_table_check_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.check_record_id IS NULL THEN
        SELECT c.record_id INTO NEW.check_record_id FROM gomar.pos_table_checks c
        WHERE c.id=NEW.check_id AND c.outlet_id=NEW.outlet_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
    previous_fk TEXT;
    tab_column TEXT;
BEGIN
    FOR relation, previous_fk, tab_column IN VALUES
        ('pos_table_check_items','pos_table_check_items_check_id_outlet_id_fkey',''),
        ('pos_table_check_retirements','pos_table_check_retirements_check_id_outlet_id_table_numbe_fkey',',table_number'),
        ('pos_table_check_slots','pos_table_check_slots_check_id_outlet_id_table_number_fkey',',table_number'),
        ('pos_table_tender_events','pos_table_tender_events_check_id_outlet_id_fkey',''),
        ('pos_table_finalizations','pos_table_finalizations_check_id_outlet_id_table_number_fkey',',table_number'),
        ('pos_table_finalization_legs',NULL,'')
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN check_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''pos_table_checks'', check_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN check_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN check_record_id SET NOT NULL', relation);
        IF previous_fk IS NOT NULL THEN
            EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I,
                ADD CONSTRAINT check_record_scope_fkey FOREIGN KEY(check_record_id,outlet_id%s,check_id)
                    REFERENCES gomar.pos_table_checks(record_id,outlet_id%s,id) ON DELETE RESTRICT',
                relation,previous_fk,tab_column,tab_column);
        END IF;
        EXECUTE format('CREATE TRIGGER fill_table_check_record_id BEFORE INSERT ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_table_check_record_id()', relation);
    END LOOP;
END;
$$;

ALTER TABLE pos_table_check_retirements
    DROP CONSTRAINT pos_table_check_retirements_pkey,
    ADD CONSTRAINT pos_table_check_retirements_legacy_key UNIQUE(check_id),
    ADD CONSTRAINT pos_table_check_retirements_pkey PRIMARY KEY(check_record_id);
ALTER TABLE pos_table_finalizations
    DROP CONSTRAINT pos_table_finalizations_pkey,
    ADD CONSTRAINT pos_table_finalizations_legacy_key UNIQUE(check_id),
    ADD CONSTRAINT pos_table_finalizations_pkey PRIMARY KEY(check_record_id),
    ADD CONSTRAINT pos_table_finalizations_record_outlet_key UNIQUE(check_record_id,outlet_id,check_id),
    ADD CONSTRAINT pos_table_finalizations_sale_record_id_key UNIQUE(sale_record_id);
ALTER TABLE pos_table_finalization_legs
    DROP CONSTRAINT pos_table_finalization_legs_check_id_outlet_id_fkey,
    ADD CONSTRAINT finalization_record_scope_fkey FOREIGN KEY(check_record_id,outlet_id,check_id)
        REFERENCES pos_table_finalizations(check_record_id,outlet_id,check_id) ON DELETE RESTRICT;

ALTER TABLE pos_table_tender_events
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('pos_table_tender_events', id)) STORED,
    ADD COLUMN target_record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('pos_table_tender_events', target_id)) STORED;
ALTER TABLE pos_table_tender_events ALTER COLUMN record_id DROP EXPRESSION, ALTER COLUMN target_record_id DROP EXPRESSION;
ALTER TABLE pos_table_tender_events
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT pos_table_tender_events_pkey,
    ADD CONSTRAINT pos_table_tender_events_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT pos_table_tender_events_legacy_key UNIQUE(id),
    ADD CONSTRAINT pos_table_tender_events_record_check_key UNIQUE(record_id,outlet_id,check_record_id,kind,id),
    DROP CONSTRAINT pos_table_tender_events_target_id_outlet_id_check_id_targe_fkey,
    ADD CONSTRAINT tender_target_record_nullness CHECK((target_id IS NULL)=(target_record_id IS NULL)),
    ADD CONSTRAINT tender_target_record_fkey FOREIGN KEY(target_record_id,outlet_id,check_record_id,target_kind,target_id)
        REFERENCES pos_table_tender_events(record_id,outlet_id,check_record_id,kind,id) ON DELETE RESTRICT;

ALTER TABLE pos_table_finalizations ADD COLUMN tender_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('pos_table_tender_events', tender_revision)) STORED;
ALTER TABLE pos_table_finalizations ALTER COLUMN tender_record_id DROP EXPRESSION;
ALTER TABLE pos_table_finalizations
    ALTER COLUMN tender_record_id SET NOT NULL,
    DROP CONSTRAINT pos_table_finalizations_tender_revision_outlet_id_check_id_fkey,
    ADD CONSTRAINT tender_revision_record_fkey FOREIGN KEY(tender_record_id,outlet_id,check_record_id,revision_kind,tender_revision)
        REFERENCES pos_table_tender_events(record_id,outlet_id,check_record_id,kind,id) ON DELETE RESTRICT;

ALTER TABLE pos_table_finalization_legs ADD COLUMN tender_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('pos_table_tender_events', tender_id)) STORED;
ALTER TABLE pos_table_finalization_legs ALTER COLUMN tender_record_id DROP EXPRESSION;
ALTER TABLE pos_table_finalization_legs
    ALTER COLUMN tender_record_id SET NOT NULL,
    DROP CONSTRAINT pos_table_finalization_legs_pkey,
    ADD CONSTRAINT pos_table_finalization_legs_legacy_key UNIQUE(check_id,tender_id),
    ADD CONSTRAINT pos_table_finalization_legs_pkey PRIMARY KEY(check_record_id,tender_record_id),
    DROP CONSTRAINT pos_table_finalization_legs_tender_id_outlet_id_check_id_t_fkey,
    ADD CONSTRAINT tender_record_fkey FOREIGN KEY(tender_record_id,outlet_id,check_record_id,tender_kind,tender_id)
        REFERENCES pos_table_tender_events(record_id,outlet_id,check_record_id,kind,id) ON DELETE RESTRICT;

CREATE FUNCTION gomar.fill_tender_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_TABLE_NAME='pos_table_tender_events' THEN
        IF NEW.target_id IS NOT NULL AND NEW.target_record_id IS NULL THEN
            SELECT t.record_id INTO NEW.target_record_id FROM gomar.pos_table_tender_events t
            WHERE t.id=NEW.target_id AND t.outlet_id=NEW.outlet_id AND t.check_id=NEW.check_id;
        END IF;
    ELSIF NEW.tender_record_id IS NULL THEN
        IF TG_TABLE_NAME='pos_table_finalizations' THEN
            SELECT t.record_id INTO NEW.tender_record_id FROM gomar.pos_table_tender_events t
            WHERE t.id=NEW.tender_revision AND t.outlet_id=NEW.outlet_id AND t.check_id=NEW.check_id;
        ELSE
            SELECT t.record_id INTO NEW.tender_record_id FROM gomar.pos_table_tender_events t
            WHERE t.id=NEW.tender_id AND t.outlet_id=NEW.outlet_id AND t.check_id=NEW.check_id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fill_tender_record_id BEFORE INSERT ON pos_table_tender_events
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_tender_record_id();
CREATE TRIGGER fill_tender_record_id BEFORE INSERT ON pos_table_finalizations
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_tender_record_id();
CREATE TRIGGER fill_tender_record_id BEFORE INSERT ON pos_table_finalization_legs
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_tender_record_id();
