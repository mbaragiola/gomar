ALTER TABLE suppliers ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('suppliers', id)) STORED;
ALTER TABLE suppliers ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE suppliers
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT suppliers_record_legacy_key UNIQUE(record_id,id);

ALTER TABLE documents ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('documents', id)) STORED;
ALTER TABLE documents ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE documents
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    ADD CONSTRAINT documents_record_legacy_key UNIQUE(record_id,id);

CREATE FUNCTION gomar.fill_supplier_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP='UPDATE' AND NEW.supplier_id IS DISTINCT FROM OLD.supplier_id
        AND NEW.supplier_record_id IS NOT DISTINCT FROM OLD.supplier_record_id THEN
        NEW.supplier_record_id := NULL;
    END IF;
    IF NEW.supplier_id IS NOT NULL AND NEW.supplier_record_id IS NULL THEN
        SELECT s.record_id INTO NEW.supplier_record_id FROM gomar.suppliers s WHERE s.id=NEW.supplier_id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION gomar.fill_document_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_TABLE_NAME='ap_payables' THEN
        IF NEW.source_document_record_id IS NULL THEN
            SELECT d.record_id INTO NEW.source_document_record_id FROM gomar.documents d WHERE d.id=NEW.source_document_id;
        END IF;
    ELSIF NEW.document_id IS NOT NULL AND NEW.document_record_id IS NULL THEN
        SELECT d.record_id INTO NEW.document_record_id FROM gomar.documents d WHERE d.id=NEW.document_id;
    END IF;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    relation TEXT;
    old_column TEXT;
    parent TEXT;
    new_column TEXT;
    delete_rule TEXT;
    fill_trigger TEXT;
BEGIN
    FOR relation,old_column,parent,delete_rule IN VALUES
        ('admin_supplier_history','supplier_id','suppliers','NO ACTION'),
        ('ap_payables','supplier_id','suppliers','NO ACTION'),
        ('ap_payments','supplier_id','suppliers','NO ACTION'),
        ('documents','supplier_id','suppliers','NO ACTION'),
        ('mcp_supplier_legal_name_audit','supplier_id','suppliers','NO ACTION'),
        ('mcp_supplier_legal_name_proposals','supplier_id','suppliers','RESTRICT'),
        ('ap_payables','source_document_id','documents','NO ACTION'),
        ('document_attachments','document_id','documents','NO ACTION'),
        ('document_audit','document_id','documents','NO ACTION'),
        ('mcp_document_draft_proposals','document_id','documents','RESTRICT'),
        ('mcp_document_edit_proposals','document_id','documents','RESTRICT'),
        ('mcp_document_number_proposals','document_id','documents','RESTRICT'),
        ('mcp_document_point_of_sale_proposals','document_id','documents','RESTRICT'),
        ('mcp_document_review_proposals','document_id','documents','RESTRICT')
    LOOP
        new_column := replace(old_column,'_id','_record_id');
        fill_trigger := CASE WHEN parent='suppliers' THEN 'fill_supplier_record_id' ELSE 'fill_document_record_id' END;
        EXECUTE format('ALTER TABLE %I ADD COLUMN %I UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%L,%I)) STORED', relation,new_column,parent,old_column);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN %I DROP EXPRESSION', relation,new_column);
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I,
            ADD CONSTRAINT %I CHECK ((%I IS NULL)=(%I IS NULL)),
            ADD CONSTRAINT %I FOREIGN KEY(%I,%I) REFERENCES gomar.%I(record_id,id) ON DELETE %s',
            relation,relation || '_' || old_column || '_fkey',
            new_column || '_nullness',new_column,old_column,
            new_column || '_fkey',new_column,old_column,parent,delete_rule);
        EXECUTE format('CREATE TRIGGER %I BEFORE INSERT OR UPDATE OF %I,%I ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.%I()', fill_trigger,old_column,new_column,relation,fill_trigger);
    END LOOP;
END;
$$;

ALTER TABLE suppliers DROP CONSTRAINT suppliers_pkey,
    ADD CONSTRAINT suppliers_legacy_key UNIQUE(id), ADD CONSTRAINT suppliers_pkey PRIMARY KEY(record_id);
ALTER TABLE documents DROP CONSTRAINT documents_pkey,
    ADD CONSTRAINT documents_legacy_key UNIQUE(id), ADD CONSTRAINT documents_pkey PRIMARY KEY(record_id);

ALTER TABLE mcp_supplier_legal_name_audit
    ALTER COLUMN supplier_record_id SET NOT NULL,
    DROP CONSTRAINT mcp_supplier_legal_name_audit_pkey,
    ADD CONSTRAINT mcp_supplier_legal_name_audit_pkey PRIMARY KEY(supplier_record_id,supplier_revision),
    ADD CONSTRAINT mcp_supplier_legal_name_audit_legacy_key UNIQUE(supplier_id,supplier_revision);

DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY['document_attachments','document_audit']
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
