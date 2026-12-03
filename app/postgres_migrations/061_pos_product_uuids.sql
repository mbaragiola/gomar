ALTER TABLE pos_products
    ADD COLUMN record_id UUID GENERATED ALWAYS AS (gomar.legacy_record_uuid('pos_products', id)) STORED;
ALTER TABLE pos_products ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE pos_products
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT pos_products_pkey,
    ADD CONSTRAINT pos_products_legacy_key UNIQUE (id),
    ADD CONSTRAINT pos_products_pkey PRIMARY KEY (record_id),
    ADD CONSTRAINT pos_products_paired_key UNIQUE (record_id, outlet_id, id);

CREATE FUNCTION gomar.fill_pos_product_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.product_id IS NOT NULL AND NEW.product_record_id IS NULL THEN
        SELECT p.record_id INTO NEW.product_record_id
            FROM gomar.pos_products p WHERE p.id=NEW.product_id AND p.outlet_id=NEW.outlet_id;
    END IF;
    RETURN NEW;
END;
$$;

-- Materialize the old mapping during the table rewrite. These tables
-- include immutable sale lines, versions and stock movements.
DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY[
        'pos_product_versions', 'pos_sale_items', 'pos_table_check_items', 'stock_products', 'stock_movements',
        'mcp_pos_catalog_proposals', 'mcp_pos_create_proposals', 'mcp_pos_rename_proposals',
        'mcp_stock_minimum_proposals', 'mcp_stock_product_setup_proposals', 'mcp_stock_tracking_proposals'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN product_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''pos_products'', product_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN product_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ADD CONSTRAINT product_record_id_nullness
            CHECK ((product_record_id IS NULL) = (product_id IS NULL))', relation);
        EXECUTE format('CREATE TRIGGER fill_pos_product_record_id BEFORE INSERT OR UPDATE OF product_id, product_record_id
            ON %I FOR EACH ROW EXECUTE FUNCTION gomar.fill_pos_product_record_id()', relation);
    END LOOP;
END;
$$;

ALTER TABLE pos_products DROP CONSTRAINT pos_products_current_version;
ALTER TABLE pos_sale_items DROP CONSTRAINT pos_sale_items_product_id_outlet_id_revision_fkey;
ALTER TABLE pos_table_check_items DROP CONSTRAINT pos_table_check_items_product_id_outlet_id_revision_fkey;
ALTER TABLE mcp_pos_catalog_proposals DROP CONSTRAINT mcp_pos_catalog_proposals_product_id_outlet_id_product_rev_fkey;
ALTER TABLE mcp_pos_create_proposals DROP CONSTRAINT mcp_pos_create_proposals_product_id_outlet_id_product_revi_fkey;
ALTER TABLE mcp_pos_rename_proposals DROP CONSTRAINT mcp_pos_rename_proposals_product_id_outlet_id_product_revi_fkey;

ALTER TABLE pos_product_versions
    ALTER COLUMN product_record_id SET NOT NULL,
    DROP CONSTRAINT pos_product_versions_pkey,
    DROP CONSTRAINT pos_product_versions_product_id_outlet_id_fkey,
    ADD CONSTRAINT pos_product_versions_pkey PRIMARY KEY (product_record_id, outlet_id, revision),
    ADD CONSTRAINT pos_product_versions_legacy_key UNIQUE (product_id, outlet_id, revision),
    ADD CONSTRAINT pos_product_versions_paired_key UNIQUE (product_record_id, outlet_id, revision, product_id),
    ADD CONSTRAINT pos_product_versions_product_record_id_fkey FOREIGN KEY (product_record_id, outlet_id, product_id)
        REFERENCES pos_products(record_id, outlet_id, id) ON DELETE RESTRICT;
ALTER TABLE pos_products ADD CONSTRAINT pos_products_current_version
    FOREIGN KEY (record_id, outlet_id, current_revision)
    REFERENCES pos_product_versions(product_record_id, outlet_id, revision) DEFERRABLE INITIALLY DEFERRED;

DO $$
DECLARE
    relation TEXT;
    version_column TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY[
        'pos_sale_items', 'pos_table_check_items',
        'mcp_pos_catalog_proposals', 'mcp_pos_create_proposals', 'mcp_pos_rename_proposals'
    ]
    LOOP
        version_column := CASE WHEN relation IN ('pos_sale_items','pos_table_check_items') THEN 'revision' ELSE 'product_revision' END;
        EXECUTE format('ALTER TABLE %I ADD CONSTRAINT product_record_version_fkey
            FOREIGN KEY (product_record_id, outlet_id, %I, product_id)
            REFERENCES pos_product_versions(product_record_id, outlet_id, revision, product_id) ON DELETE RESTRICT',
            relation, version_column);
    END LOOP;
END;
$$;

ALTER TABLE mcp_stock_minimum_proposals DROP CONSTRAINT mcp_stock_minimum_proposals_product_id_outlet_id_fkey,
    ADD CONSTRAINT product_record_id_fkey FOREIGN KEY (product_record_id, outlet_id, product_id)
        REFERENCES pos_products(record_id, outlet_id, id) ON DELETE RESTRICT;
ALTER TABLE mcp_stock_product_setup_proposals DROP CONSTRAINT mcp_stock_product_setup_proposals_product_id_outlet_id_fkey,
    ADD CONSTRAINT product_record_id_fkey FOREIGN KEY (product_record_id, outlet_id, product_id)
        REFERENCES pos_products(record_id, outlet_id, id) ON DELETE RESTRICT;
ALTER TABLE mcp_stock_tracking_proposals DROP CONSTRAINT mcp_stock_tracking_proposals_product_id_outlet_id_fkey,
    ADD CONSTRAINT product_record_id_fkey FOREIGN KEY (product_record_id, outlet_id, product_id)
        REFERENCES pos_products(record_id, outlet_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_products
    DROP CONSTRAINT stock_products_product_id_outlet_id_fkey,
    ADD CONSTRAINT product_record_id_fkey FOREIGN KEY (product_record_id, outlet_id, product_id)
        REFERENCES pos_products(record_id, outlet_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT stock_products_paired_key UNIQUE (outlet_id, product_record_id, product_id);
ALTER TABLE pos_sale_items
    ADD CONSTRAINT pos_sale_items_paired_key UNIQUE (sale_id, product_record_id, product_id);
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_outlet_id_product_id_fkey,
    DROP CONSTRAINT stock_movements_sale_id_product_id_fkey,
    ADD CONSTRAINT stock_movements_stock_product_record_id_fkey
        FOREIGN KEY (outlet_id, product_record_id, product_id)
        REFERENCES stock_products(outlet_id, product_record_id, product_id) ON DELETE RESTRICT,
    ADD CONSTRAINT stock_movements_sale_product_record_id_fkey
        FOREIGN KEY (sale_id, product_record_id, product_id)
        REFERENCES pos_sale_items(sale_id, product_record_id, product_id) ON DELETE RESTRICT;
