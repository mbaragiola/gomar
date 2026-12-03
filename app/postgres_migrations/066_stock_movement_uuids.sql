ALTER TABLE mcp_stock_adjustment_proposals DROP CONSTRAINT mcp_stock_adjustment_proposals_movement_id_fkey;
ALTER TABLE mcp_stock_receipt_proposals DROP CONSTRAINT mcp_stock_receipt_proposals_movement_id_outlet_id_fkey;

ALTER TABLE stock_movements ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('stock_movements', id)) STORED;
ALTER TABLE stock_movements ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE stock_movements
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT stock_movements_pkey,
    ADD CONSTRAINT stock_movements_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT stock_movements_legacy_key UNIQUE(id),
    ADD CONSTRAINT stock_movements_record_outlet_key UNIQUE(record_id,outlet_id,id);

CREATE FUNCTION gomar.fill_stock_movement_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.movement_id IS NOT NULL AND NEW.movement_record_id IS NULL THEN
        SELECT m.record_id INTO NEW.movement_record_id FROM gomar.stock_movements m
        WHERE m.id=NEW.movement_id AND m.outlet_id=NEW.outlet_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY['mcp_stock_adjustment_proposals','mcp_stock_receipt_proposals']
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN movement_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''stock_movements'', movement_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN movement_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ADD CONSTRAINT movement_record_nullness
            CHECK ((movement_record_id IS NULL)=(movement_id IS NULL)),
            ADD CONSTRAINT movement_record_outlet_fkey FOREIGN KEY(movement_record_id,outlet_id,movement_id)
                REFERENCES gomar.stock_movements(record_id,outlet_id,id) ON DELETE RESTRICT', relation);
        EXECUTE format('CREATE TRIGGER fill_stock_movement_record_id BEFORE INSERT OR UPDATE OF movement_id,movement_record_id ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_stock_movement_record_id()', relation);
    END LOOP;
END;
$$;
