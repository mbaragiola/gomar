DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY[
        'ap_payables','ap_payments','ap_allocations','ap_ledger','ap_financial_events','ap_receipts'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%L,id)) STORED', relation,relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id SET NOT NULL,
            ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(), ADD CONSTRAINT %I UNIQUE(record_id,id)',
            relation,relation || '_record_legacy_key');
    END LOOP;
END;
$$;

CREATE FUNCTION gomar.fill_payable_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.payable_id IS NOT NULL AND NEW.payable_record_id IS NULL THEN
        SELECT p.record_id INTO NEW.payable_record_id FROM gomar.ap_payables p WHERE p.id=NEW.payable_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION gomar.fill_payment_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.payment_id IS NOT NULL AND NEW.payment_record_id IS NULL THEN
        SELECT p.record_id INTO NEW.payment_record_id FROM gomar.ap_payments p WHERE p.id=NEW.payment_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION gomar.fill_payment_reversal_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.reversal_of_id IS NOT NULL AND NEW.reversal_of_record_id IS NULL THEN
        SELECT p.record_id INTO NEW.reversal_of_record_id FROM gomar.ap_payments p WHERE p.id=NEW.reversal_of_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION gomar.fill_allocation_reversal_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.reverses_id IS NOT NULL AND NEW.reverses_record_id IS NULL THEN
        SELECT p.record_id INTO NEW.reverses_record_id FROM gomar.ap_allocations p WHERE p.id=NEW.reverses_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
    old_column TEXT;
    parent TEXT;
    fill_trigger TEXT;
    new_column TEXT;
BEGIN
    FOR relation,old_column,parent,fill_trigger IN VALUES
        ('ap_allocations','payable_id','ap_payables','fill_payable_record_id'),
        ('ap_financial_events','payable_id','ap_payables','fill_payable_record_id'),
        ('ap_ledger','payable_id','ap_payables','fill_payable_record_id'),
        ('ap_allocations','payment_id','ap_payments','fill_payment_record_id'),
        ('ap_financial_events','payment_id','ap_payments','fill_payment_record_id'),
        ('ap_ledger','payment_id','ap_payments','fill_payment_record_id'),
        ('ap_receipts','payment_id','ap_payments','fill_payment_record_id'),
        ('ap_payments','reversal_of_id','ap_payments','fill_payment_reversal_record_id'),
        ('ap_allocations','reverses_id','ap_allocations','fill_allocation_reversal_record_id')
    LOOP
        new_column := replace(old_column,'_id','_record_id');
        EXECUTE format('ALTER TABLE %I ADD COLUMN %I UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%L,%I)) STORED', relation,new_column,parent,old_column);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN %I DROP EXPRESSION', relation,new_column);
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I,
            ADD CONSTRAINT %I CHECK ((%I IS NULL)=(%I IS NULL)),
            ADD CONSTRAINT %I FOREIGN KEY(%I,%I) REFERENCES gomar.%I(record_id,id)',
            relation,relation || '_' || old_column || '_fkey',
            new_column || '_nullness',new_column,old_column,
            new_column || '_fkey',new_column,old_column,parent);
        EXECUTE format('CREATE TRIGGER %I BEFORE INSERT ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.%I()', fill_trigger,relation,fill_trigger);
    END LOOP;

    FOREACH relation IN ARRAY ARRAY[
        'ap_payables','ap_payments','ap_allocations','ap_ledger','ap_financial_events','ap_receipts'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I,
            ADD CONSTRAINT %I UNIQUE(id), ADD CONSTRAINT %I PRIMARY KEY(record_id)',
            relation,relation || '_pkey',relation || '_legacy_key',relation || '_pkey');
    END LOOP;
END;
$$;

ALTER TABLE ap_payables ADD CONSTRAINT ap_payables_document_record_key UNIQUE(source_document_record_id);
ALTER TABLE ap_allocations
    ADD CONSTRAINT ap_allocations_payment_payable_record_key UNIQUE(payment_record_id,payable_record_id),
    ADD CONSTRAINT ap_allocations_reverses_record_key UNIQUE(reverses_record_id);
ALTER TABLE ap_payments ADD CONSTRAINT ap_payments_reversal_record_key UNIQUE(reversal_of_record_id);
ALTER TABLE ap_receipts ADD CONSTRAINT ap_receipts_payment_record_key UNIQUE(payment_record_id);
CREATE TRIGGER ap_payable_record_keys_no_update
    BEFORE UPDATE OF record_id,supplier_record_id,source_document_record_id ON ap_payables
    FOR EACH ROW EXECUTE FUNCTION gomar.gomar_reject_history_mutation();
CREATE TRIGGER ap_payment_record_keys_no_update
    BEFORE UPDATE OF record_id,supplier_record_id,reversal_of_record_id ON ap_payments
    FOR EACH ROW EXECUTE FUNCTION gomar.gomar_reject_history_mutation();
