ALTER TABLE delivery_orders ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('delivery_orders',id)) STORED;
ALTER TABLE delivery_orders ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE delivery_orders
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT delivery_orders_pkey,
    ADD CONSTRAINT delivery_orders_pkey PRIMARY KEY(record_id),
    ADD CONSTRAINT delivery_orders_legacy_key UNIQUE(id),
    ADD CONSTRAINT delivery_orders_record_store_key UNIQUE(record_id,provider,external_store_id,id);

ALTER TABLE delivery_order_events ADD COLUMN order_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('delivery_orders',order_id)) STORED;
ALTER TABLE delivery_order_events ALTER COLUMN order_record_id DROP EXPRESSION;
ALTER TABLE delivery_order_events
    ALTER COLUMN order_record_id SET NOT NULL,
    DROP CONSTRAINT delivery_order_events_order_id_provider_external_store_id_fkey,
    ADD CONSTRAINT delivery_events_order_record_fkey FOREIGN KEY(order_record_id,provider,external_store_id,order_id)
        REFERENCES delivery_orders(record_id,provider,external_store_id,id) ON DELETE RESTRICT;

CREATE FUNCTION gomar.fill_delivery_order_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.order_record_id IS NULL THEN
        SELECT o.record_id INTO NEW.order_record_id FROM gomar.delivery_orders o
        WHERE o.id=NEW.order_id AND o.provider=NEW.provider AND o.external_store_id=NEW.external_store_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fill_delivery_order_record_id BEFORE INSERT ON delivery_order_events
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_delivery_order_record_id();
