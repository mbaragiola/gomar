DROP TRIGGER reconciliation_row_highwater_after_insert ON reconciliation_detail_rows;

CREATE OR REPLACE FUNCTION gomar.gomar_set_reconciliation_row_highwater() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $row$
DECLARE
    max_row_id BIGINT;
BEGIN
    SELECT MAX(id) INTO max_row_id FROM inserted;
    IF max_row_id IS NOT NULL THEN
        UPDATE gomar.reconciliation_source_highwater
            SET row_id = GREATEST(row_id, max_row_id)
            WHERE singleton = 1;
    END IF;
    RETURN NULL;
END;
$row$;

CREATE TRIGGER reconciliation_row_highwater_after_insert
    AFTER INSERT ON reconciliation_detail_rows
    REFERENCING NEW TABLE AS inserted
    FOR EACH STATEMENT
    EXECUTE FUNCTION gomar.gomar_set_reconciliation_row_highwater();
