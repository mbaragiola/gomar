ALTER TABLE pos_sales ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('pos_sales', id)) STORED;
ALTER TABLE pos_sales ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE pos_sales
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT pos_sales_pkey,
    ADD CONSTRAINT pos_sales_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT pos_sales_legacy_id_key UNIQUE(id),
    ADD CONSTRAINT pos_sales_record_outlet_key UNIQUE(record_id, outlet_id),
    ADD CONSTRAINT pos_sales_record_outlet_legacy_key UNIQUE(record_id, outlet_id, id);

CREATE FUNCTION gomar.fill_sale_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.sale_id IS NOT NULL AND NEW.sale_record_id IS NULL THEN
        SELECT s.record_id INTO NEW.sale_record_id FROM gomar.pos_sales s
        WHERE s.id=NEW.sale_id AND s.outlet_id=NEW.outlet_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY['pos_sale_items','pos_table_finalizations','stock_movements']
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN sale_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''pos_sales'', sale_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN sale_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ADD CONSTRAINT sale_record_id_nullness
            CHECK ((sale_id IS NULL)=(sale_record_id IS NULL)), DROP CONSTRAINT %I,
            ADD CONSTRAINT sale_record_outlet_fkey FOREIGN KEY(sale_record_id, outlet_id, sale_id)
                REFERENCES gomar.pos_sales(record_id, outlet_id, id) ON DELETE RESTRICT',
            relation, relation || '_sale_id_outlet_id_fkey');
        EXECUTE format('CREATE TRIGGER fill_sale_record_id BEFORE INSERT ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_sale_record_id()', relation);
    END LOOP;
END;
$$;

ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_sale_product_record_id_fkey;
ALTER TABLE pos_sale_items
    ALTER COLUMN sale_record_id SET NOT NULL,
    ALTER COLUMN product_record_id SET NOT NULL,
    DROP CONSTRAINT pos_sale_items_pkey,
    DROP CONSTRAINT pos_sale_items_paired_key,
    ADD CONSTRAINT pos_sale_items_pkey PRIMARY KEY(sale_record_id, product_record_id),
    ADD CONSTRAINT pos_sale_items_legacy_key UNIQUE(sale_id, product_id);
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_sale_product_record_id_fkey
    FOREIGN KEY(sale_record_id, product_record_id) REFERENCES pos_sale_items(sale_record_id, product_record_id) ON DELETE RESTRICT;

ALTER TABLE tenant_sales_exports ADD CONSTRAINT tenant_sales_exports_branch_key UNIQUE(actor_id, request_id, outlet_id);
CREATE TABLE tenant_sales_export_rows (
    actor_id BIGINT NOT NULL,
    request_id TEXT COLLATE "C" NOT NULL,
    outlet_id BIGINT NOT NULL,
    position INTEGER NOT NULL CHECK(position BETWEEN 1 AND 1000),
    sale_record_id UUID NOT NULL,
    PRIMARY KEY(actor_id,request_id,position),
    UNIQUE(actor_id,request_id,sale_record_id),
    FOREIGN KEY(actor_id,request_id,outlet_id) REFERENCES tenant_sales_exports(actor_id,request_id,outlet_id),
    FOREIGN KEY(sale_record_id,outlet_id) REFERENCES pos_sales(record_id,outlet_id)
);
INSERT INTO tenant_sales_export_rows(actor_id,request_id,outlet_id,position,sale_record_id)
    SELECT e.actor_id,e.request_id,e.outlet_id,item.position,s.record_id
    FROM tenant_sales_exports e
    CROSS JOIN LATERAL jsonb_array_elements_text(e.sale_ids) WITH ORDINALITY AS item(id,position)
    LEFT JOIN pos_sales s ON s.id=item.id::bigint AND s.outlet_id=e.outlet_id;
ALTER TABLE tenant_sales_exports DROP COLUMN sale_ids;
CREATE TRIGGER tenant_sales_export_rows_immutable BEFORE UPDATE OR DELETE ON tenant_sales_export_rows
    FOR EACH ROW EXECUTE FUNCTION gomar.gomar_reject_history_mutation();
