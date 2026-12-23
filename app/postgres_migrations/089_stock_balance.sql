-- The movement ledger is append-only. Keep the balance in the same transaction.
LOCK TABLE stock_movements IN SHARE ROW EXCLUSIVE MODE;
ALTER TABLE stock_products ADD COLUMN balance BIGINT NOT NULL DEFAULT 0;
UPDATE stock_products p SET balance = totals.balance
FROM (SELECT outlet_id, product_id, SUM(delta) AS balance
      FROM stock_movements GROUP BY outlet_id, product_id) totals
WHERE p.outlet_id = totals.outlet_id AND p.product_id = totals.product_id;

CREATE FUNCTION gomar.apply_stock_delta() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE gomar.stock_products SET balance = balance + NEW.delta
    WHERE outlet_id = NEW.outlet_id AND product_id = NEW.product_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'missing stock product';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER apply_stock_delta AFTER INSERT ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION gomar.apply_stock_delta();

CREATE INDEX stock_movements_recent ON stock_movements(outlet_id, product_id, recorded_at DESC, id DESC);
