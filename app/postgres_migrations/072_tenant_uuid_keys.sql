-- The tenant references include scoped foreign keys whose tenant columns are
-- inherited from their parent. Use the audited 071 map for the entire graph.
-- Drain deferred catalog-version checks before rewriting populated tables.
SET CONSTRAINTS ALL IMMEDIATE;

CREATE TEMP TABLE tenant_record_columns (
    relation TEXT NOT NULL, legacy TEXT NOT NULL, native TEXT NOT NULL,
    root TEXT NOT NULL, already_linked BOOLEAN NOT NULL, required BOOLEAN NOT NULL,
    PRIMARY KEY(relation,legacy)
) ON COMMIT DROP;

INSERT INTO tenant_record_columns VALUES
    ('access_events','actor_id','actor_record_id','users',false,true),
    ('access_events','entity_id','entity_record_id','entities',false,true),
    ('access_events','membership_id','membership_record_id','memberships',false,true),
    ('admin_legal_entity_history','actor_id','actor_record_id','users',false,true),
    ('admin_legal_entity_history','entity_id','entity_record_id','entities',false,true),
    ('admin_outlet_history','actor_id','actor_record_id','users',false,true),
    ('admin_outlet_history','outlet_id','outlet_record_id','outlets',false,true),
    ('admin_recovery_sessions','user_id','user_record_id','users',true,true),
    ('admin_supplier_history','actor_id','actor_record_id','users',false,true),
    ('ap_financial_events','actor_id','actor_record_id','users',false,true),
    ('ap_financial_events','entity_id','entity_record_id','entities',false,true),
    ('ap_ledger','actor_id','actor_record_id','users',false,true),
    ('ap_payables','entity_id','entity_record_id','entities',false,true),
    ('ap_payables','outlet_id','outlet_record_id','outlets',false,true),
    ('ap_payables','posted_by_id','posted_by_record_id','users',false,true),
    ('ap_payments','created_by_id','created_by_record_id','users',false,true),
    ('ap_payments','entity_id','entity_record_id','entities',false,true),
    ('ap_payments','outlet_id','outlet_record_id','outlets',false,true),
    ('ap_payments','posted_by_id','posted_by_record_id','users',false,false),
    ('ap_receipts','uploaded_by_id','uploaded_by_record_id','users',false,true),
    ('delivery_orders','outlet_id','outlet_record_id','outlets',false,true),
    ('delivery_sources','outlet_id','outlet_record_id','outlets',false,true),
    ('discovery_entity_class','entity_id','entity_record_id','entities',false,true),
    ('discovery_paid_outlet','entity_id','entity_record_id','entities',false,true),
    ('discovery_paid_outlet','outlet_id','outlet_record_id','outlets',false,true),
    ('document_attachments','created_by_id','created_by_record_id','users',false,true),
    ('document_audit','actor_id','actor_record_id','users',false,true),
    ('documents','created_by_id','created_by_record_id','users',false,false),
    ('documents','deleted_by_id','deleted_by_record_id','users',false,false),
    ('documents','entity_id','entity_record_id','entities',false,true),
    ('documents','outlet_id','outlet_record_id','outlets',false,true),
    ('documents','updated_by_id','updated_by_record_id','users',false,false),
    ('entities','id','record_id','entities',true,true),
    ('intake_operations','entity_id','entity_record_id','entities',false,true),
    ('intake_operations','outlet_id','outlet_record_id','outlets',false,true),
    ('intake_operations','user_id','user_record_id','users',false,true),
    ('knowledge_article_versions','actor_id','actor_record_id','users',false,true),
    ('knowledge_articles','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_document_draft_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_document_draft_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_document_draft_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_document_edit_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_document_edit_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_document_edit_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_document_number_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_document_number_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_document_number_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_document_point_of_sale_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_document_point_of_sale_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_document_point_of_sale_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_document_review_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_document_review_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_document_review_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_outlet_display_label_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_outlet_display_label_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_outlet_display_label_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_pos_catalog_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_pos_catalog_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_pos_catalog_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_pos_create_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_pos_create_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_pos_create_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_pos_rename_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_pos_rename_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_pos_rename_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_proposal_sessions','actor_id','actor_record_id','users',false,true),
    ('mcp_proposal_sessions','entity_id','entity_record_id','entities',false,true),
    ('mcp_proposal_sessions','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_read_tokens','entity_id','entity_record_id','entities',false,true),
    ('mcp_read_tokens','outlet_id','outlet_record_id','outlets',false,false),
    ('mcp_read_tokens','user_id','user_record_id','users',false,true),
    ('mcp_reconciliation_draft_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reconciliation_draft_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reconciliation_draft_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_reservation_cancel_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reservation_cancel_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reservation_cancel_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_reservation_confirm_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reservation_confirm_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reservation_confirm_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_reservation_policy_notice_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reservation_policy_notice_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reservation_policy_notice_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_reservation_slot_add_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reservation_slot_add_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reservation_slot_add_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_reservation_table_add_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_reservation_table_add_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_reservation_table_add_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_stock_adjustment_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_stock_adjustment_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_stock_adjustment_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_stock_minimum_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_stock_minimum_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_stock_minimum_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_stock_product_setup_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_stock_product_setup_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_stock_product_setup_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_stock_receipt_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_stock_receipt_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_stock_receipt_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_stock_tracking_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_stock_tracking_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_stock_tracking_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_supplier_legal_name_audit','actor_id','actor_record_id','users',false,true),
    ('mcp_supplier_legal_name_audit','authorization_outlet_id','authorization_outlet_record_id','outlets',false,true),
    ('mcp_supplier_legal_name_audit','entity_id','entity_record_id','entities',false,true),
    ('mcp_supplier_legal_name_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_supplier_legal_name_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_supplier_legal_name_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_wiki_edit_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_wiki_edit_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_wiki_edit_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_wiki_proposal_tokens','actor_id','actor_record_id','users',false,true),
    ('mcp_wiki_proposal_tokens','entity_id','entity_record_id','entities',false,true),
    ('mcp_wiki_proposal_tokens','outlet_id','outlet_record_id','outlets',false,true),
    ('mcp_wiki_proposals','actor_id','actor_record_id','users',false,true),
    ('mcp_wiki_proposals','entity_id','entity_record_id','entities',false,true),
    ('mcp_wiki_proposals','outlet_id','outlet_record_id','outlets',false,true),
    ('memberships','entity_id','entity_record_id','entities',true,true),
    ('memberships','id','record_id','memberships',true,true),
    ('memberships','user_id','user_record_id','users',true,true),
    ('native_owner_approval_revocations','operator_id','operator_record_id','users',false,true),
    ('native_owner_approvals','operator_id','operator_record_id','users',false,true),
    ('native_owner_designations','claimant_id','claimant_record_id','users',false,true),
    ('native_owner_designations','designated_by','designated_by_record_id','users',false,true),
    ('native_owner_install_drafts','approved_by','approved_by_record_id','users',false,true),
    ('native_owner_pending_installs','planned_owner_id','planned_owner_record_id','users',false,true),
    ('native_signup_plans','authored_by','authored_by_record_id','users',false,true),
    ('ocr_consent_events','actor_id','actor_record_id','users',false,true),
    ('ocr_consent_events','entity_id','entity_record_id','entities',false,true),
    ('ocr_consent_events','outlet_id','outlet_record_id','outlets',false,true),
    ('organization_employee_events','actor_id','actor_record_id','users',false,true),
    ('organization_employee_events','employee_id','employee_record_id','users',false,true),
    ('organization_employees','entity_id','entity_record_id','entities',false,true),
    ('organization_employees','user_id','user_record_id','users',false,true),
    ('outlet_grants','membership_id','membership_record_id','memberships',true,true),
    ('outlet_grants','outlet_id','outlet_record_id','outlets',true,true),
    ('outlets','entity_id','entity_record_id','entities',true,true),
    ('outlets','id','record_id','outlets',true,true),
    ('pos_product_versions','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_products','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_sale_items','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_sales','actor_id','actor_record_id','users',false,true),
    ('pos_sales','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_check_items','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_check_retirements','actor_id','actor_record_id','users',false,true),
    ('pos_table_check_retirements','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_check_save_rejections','actor_id','actor_record_id','users',false,true),
    ('pos_table_check_save_rejections','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_check_slots','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_checks','actor_id','actor_record_id','users',false,true),
    ('pos_table_checks','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_finalization_legs','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_finalizations','outlet_id','outlet_record_id','outlets',false,true),
    ('pos_table_tender_events','actor_id','actor_record_id','users',false,true),
    ('pos_table_tender_events','outlet_id','outlet_record_id','outlets',false,true),
    ('provider_identities','user_id','user_record_id','users',true,true),
    ('reconciliation_detail_events','actor_id','actor_record_id','users',false,false),
    ('reconciliation_detail_rows','outlet_id','outlet_record_id','outlets',false,true),
    ('reconciliation_read_outlets','outlet_id','outlet_record_id','outlets',false,true),
    ('reconciliation_read_runs','created_by_id','created_by_record_id','users',false,false),
    ('reconciliation_read_runs','entity_id','entity_record_id','entities',false,true),
    ('reconciliation_read_sources','default_outlet_id','default_outlet_record_id','outlets',false,false),
    ('reconciliation_read_sources','imported_by_id','imported_by_record_id','users',false,false),
    ('reconciliation_review_decisions','actor_id','actor_record_id','users',false,true),
    ('reservation_concierge_events','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_customers','entity_id','entity_record_id','entities',false,true),
    ('reservation_menus','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_menus','updated_by','updated_by_record_id','users',false,true),
    ('reservation_private_contacts','entity_id','entity_record_id','entities',false,true),
    ('reservation_private_contacts','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_public_booking_keys','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_public_branches','entity_id','entity_record_id','entities',false,true),
    ('reservation_public_branches','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_public_businesses','entity_id','entity_record_id','entities',false,true),
    ('reservation_requests','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_slots','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_tables','outlet_id','outlet_record_id','outlets',false,true),
    ('reservation_venues','outlet_id','outlet_record_id','outlets',false,true),
    ('sessions','user_id','user_record_id','users',true,true),
    ('stock_movements','actor_id','actor_record_id','users',false,true),
    ('stock_movements','outlet_id','outlet_record_id','outlets',false,true),
    ('stock_outlets','outlet_id','outlet_record_id','outlets',false,true),
    ('stock_products','outlet_id','outlet_record_id','outlets',false,true),
    ('suppliers','entity_id','entity_record_id','entities',false,true),
    ('tenant_catalog_events','actor_id','actor_record_id','users',false,true),
    ('tenant_catalog_events','entity_id','entity_record_id','entities',false,true),
    ('tenant_catalog_events','outlet_id','outlet_record_id','outlets',false,false),
    ('tenant_sales_export_acknowledgments','actor_id','actor_record_id','users',false,true),
    ('tenant_sales_export_rows','actor_id','actor_record_id','users',false,true),
    ('tenant_sales_export_rows','outlet_id','outlet_record_id','outlets',false,true),
    ('tenant_sales_exports','actor_id','actor_record_id','users',false,true),
    ('tenant_sales_exports','entity_id','entity_record_id','entities',false,true),
    ('tenant_sales_exports','outlet_id','outlet_record_id','outlets',false,true),
    ('users','id','record_id','users',true,true);

CREATE TEMP TABLE tenant_active_update_guards ON COMMIT DROP AS
    SELECT rel.relname AS relation,t.tgname AS name,t.tgenabled AS mode
    FROM pg_trigger t JOIN pg_class rel ON rel.oid=t.tgrelid JOIN pg_namespace n ON n.oid=rel.relnamespace
    WHERE n.nspname='gomar' AND NOT t.tgisinternal AND t.tgenabled IN ('O','A') AND (t.tgtype::integer & 16)=16;

-- Materialize the existing UUID of each root, including roots inserted since 058.
-- The ALTER lock excludes application writes while any user trigger is suspended.
DO $$
DECLARE
    relation_name TEXT;
    column_info RECORD;
    guard RECORD;
    assignments TEXT;
    trigger_body TEXT;
    trigger_function TEXT;
    update_columns TEXT;
BEGIN
    FOR relation_name IN
        SELECT DISTINCT relation FROM pg_temp.tenant_record_columns WHERE NOT already_linked ORDER BY relation
    LOOP
        assignments := '';
        trigger_body := '';
        update_columns := '';
        FOR column_info IN
            SELECT * FROM pg_temp.tenant_record_columns WHERE relation=relation_name AND NOT already_linked ORDER BY legacy
        LOOP
            EXECUTE format('ALTER TABLE gomar.%I ADD COLUMN %I UUID', relation_name,column_info.native);
            assignments := concat_ws(', ',nullif(assignments,''),format('%I=(SELECT record_id FROM gomar.%I WHERE id=t.%I)',
                column_info.native,column_info.root,column_info.legacy));
            update_columns := concat_ws(', ',nullif(update_columns,''),format('%I, %I',column_info.legacy,column_info.native));
            trigger_body := trigger_body || format(
                'IF TG_OP=''UPDATE'' AND NEW.%1$I IS DISTINCT FROM OLD.%1$I
                    AND NEW.%2$I IS NOT DISTINCT FROM OLD.%2$I THEN
                    NEW.%2$I := NULL;
                END IF;
                IF NEW.%1$I IS NOT NULL AND NEW.%2$I IS NULL THEN
                    SELECT record_id INTO NEW.%2$I FROM gomar.%3$I WHERE id=NEW.%1$I;
                END IF;
                ',column_info.legacy,column_info.native,column_info.root);
        END LOOP;

        -- User UPDATE triggers can reject the backfill.
        -- Capture their active mode before changing it.
        FOR guard IN SELECT name,mode FROM pg_temp.tenant_active_update_guards WHERE relation=relation_name
        LOOP
            EXECUTE format('ALTER TABLE gomar.%I DISABLE TRIGGER %I',relation_name,guard.name);
        END LOOP;
        EXECUTE format('UPDATE gomar.%I t SET %s',relation_name,assignments);
        FOR guard IN SELECT name,mode FROM pg_temp.tenant_active_update_guards WHERE relation=relation_name
        LOOP
            EXECUTE format('ALTER TABLE gomar.%I ENABLE %sTRIGGER %I',relation_name,
                CASE WHEN guard.mode='A' THEN 'ALWAYS ' ELSE '' END,guard.name);
        END LOOP;

        FOR column_info IN
            SELECT * FROM pg_temp.tenant_record_columns WHERE relation=relation_name AND NOT already_linked ORDER BY legacy
        LOOP
            IF column_info.required THEN
                EXECUTE format('ALTER TABLE gomar.%I ALTER COLUMN %I SET NOT NULL',relation_name,column_info.native);
            ELSE
                EXECUTE format('ALTER TABLE gomar.%I ADD CONSTRAINT %I CHECK ((%I IS NULL)=(%I IS NULL))',
                    relation_name,column_info.native || '_nullable_pair',column_info.native,column_info.legacy);
            END IF;
        END LOOP;

        trigger_function := 'fill_tenant_keys_' || substr(md5(relation_name),1,16);
        EXECUTE format('CREATE FUNCTION gomar.%I() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS %L',
            trigger_function,'BEGIN ' || trigger_body || 'RETURN NEW; END;');
        EXECUTE format('CREATE TRIGGER fill_tenant_record_columns BEFORE INSERT OR UPDATE OF %s ON gomar.%I
            FOR EACH ROW EXECUTE FUNCTION gomar.%I()',update_columns,relation_name,trigger_function);
    END LOOP;
END;
$$;

-- Include product and open-check columns that already gained native links.
CREATE TEMP TABLE record_primary_replacements ON COMMIT DROP AS
WITH lookup AS (
    SELECT relation,legacy,native FROM pg_temp.tenant_record_columns
    UNION ALL VALUES
        ('pos_table_check_items','check_id','check_record_id'),
        ('pos_table_check_items','product_id','product_record_id'),
        ('stock_products','product_id','product_record_id')
)
SELECT rel.relname AS relation,c.conname AS name,c.conindid AS backing_index,
    array_agg(a.attname::text ORDER BY k.position) AS legacy,
    array_agg(coalesce(p.native,a.attname::text) ORDER BY k.position) AS native
FROM pg_constraint c
JOIN pg_class rel ON rel.oid=c.conrelid
CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS k(attnum,position)
JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.attnum
LEFT JOIN lookup p ON p.relation=rel.relname AND p.legacy=a.attname
WHERE c.connamespace='gomar'::regnamespace AND c.contype='p'
GROUP BY rel.relname,c.conname,c.conindid
HAVING bool_or(p.native IS NOT NULL);

-- Keep aliases in composite foreign keys so a write cannot combine a UUID
-- from one tenant with a legacy key from another. Replay keys, provider
-- identifiers, ordinal columns and existing FK actions stay as recorded.
CREATE TEMP TABLE tenant_foreign_replacements ON COMMIT DROP AS
WITH original AS (
    SELECT c.oid,rel.relname AS relation,parent.relname AS parent,c.conname AS name,c.conindid,
        regexp_replace(pg_get_constraintdef(c.oid),'^FOREIGN KEY \([^)]*\) REFERENCES [^(]+\([^)]*\)', '') AS options,
        array_agg(src.attname::text ORDER BY k.position) AS child,
        array_agg(dst.attname::text ORDER BY k.position) AS target,
        array_agg(child.native ORDER BY k.position) FILTER (
            WHERE dst_uuid.native IS NOT NULL AND NOT dst_uuid.native=ANY(
                ARRAY(SELECT a.attname::text FROM pg_attribute a WHERE a.attrelid=c.confrelid AND a.attnum=ANY(c.confkey))
            )
        ) AS child_uuids,
        array_agg(dst_uuid.native ORDER BY k.position) FILTER (
            WHERE dst_uuid.native IS NOT NULL AND NOT dst_uuid.native=ANY(
                ARRAY(SELECT a.attname::text FROM pg_attribute a WHERE a.attrelid=c.confrelid AND a.attnum=ANY(c.confkey))
            )
        ) AS target_uuids
    FROM pg_constraint c
    JOIN pg_class rel ON rel.oid=c.conrelid
    JOIN pg_class parent ON parent.oid=c.confrelid
    CROSS JOIN LATERAL unnest(c.conkey,c.confkey) WITH ORDINALITY AS k(srcnum,dstnum,position)
    JOIN pg_attribute src ON src.attrelid=c.conrelid AND src.attnum=k.srcnum
    JOIN pg_attribute dst ON dst.attrelid=c.confrelid AND dst.attnum=k.dstnum
    LEFT JOIN pg_temp.tenant_record_columns dst_uuid ON dst_uuid.relation=parent.relname AND dst_uuid.legacy=dst.attname
    LEFT JOIN pg_temp.tenant_record_columns child ON child.relation=rel.relname AND child.legacy=src.attname
    WHERE c.contype='f' AND c.connamespace='gomar'::regnamespace
    GROUP BY c.oid,rel.relname,parent.relname
)
SELECT relation,parent,name,child || child_uuids AS child,target || target_uuids AS target,options
FROM original
WHERE target_uuids IS NOT NULL OR conindid IN (SELECT backing_index FROM pg_temp.record_primary_replacements);

DO $$
DECLARE
    fk RECORD;
    pk RECORD;
    columns TEXT;
    old_columns TEXT;
    index_name TEXT;
BEGIN
    FOR fk IN SELECT * FROM pg_temp.tenant_foreign_replacements ORDER BY relation,name
    LOOP
        IF array_position(fk.child,NULL) IS NOT NULL OR fk.options LIKE 'FOREIGN KEY%' THEN
            RAISE EXCEPTION 'unresolved tenant foreign key %.%',fk.relation,fk.name;
        END IF;
        EXECUTE format('ALTER TABLE gomar.%I DROP CONSTRAINT %I',fk.relation,fk.name);
    END LOOP;

    FOR pk IN SELECT * FROM pg_temp.record_primary_replacements ORDER BY relation
    LOOP
        SELECT string_agg(format('%I',key),', ') INTO columns FROM unnest(pk.native) AS key;
        SELECT string_agg(format('%I',key),', ') INTO old_columns FROM unnest(pk.legacy) AS key;
        EXECUTE format('ALTER TABLE gomar.%I DROP CONSTRAINT %I,
            ADD CONSTRAINT %I PRIMARY KEY(%s), ADD UNIQUE(%s)',pk.relation,pk.name,pk.name,columns,old_columns);
    END LOOP;

    FOR fk IN SELECT * FROM pg_temp.tenant_foreign_replacements ORDER BY relation,name
    LOOP
        SELECT string_agg(format('%I',key),', ') INTO columns FROM unnest(fk.target) AS key;
        SELECT string_agg(format('%I',key),', ') INTO old_columns FROM unnest(fk.child) AS key;
        IF NOT EXISTS (
            SELECT 1 FROM pg_index i
            WHERE i.indrelid=format('gomar.%I',fk.parent)::regclass
                AND i.indisunique AND i.indimmediate AND i.indisvalid AND i.indpred IS NULL AND i.indexprs IS NULL
                AND i.indnkeyatts=cardinality(fk.target)
                AND (SELECT array_agg(a.attname::text ORDER BY a.attname)
                    FROM unnest(i.indkey) WITH ORDINALITY AS k(attnum,position)
                    JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=k.attnum
                    WHERE k.position<=i.indnkeyatts)
                    =(SELECT array_agg(key ORDER BY key) FROM unnest(fk.target) AS key)
        ) THEN
            index_name := 'tenant_reference_' || substr(md5(fk.parent || ':' || columns),1,16);
            EXECUTE format('CREATE UNIQUE INDEX %I ON gomar.%I(%s)',index_name,fk.parent,columns);
        END IF;
        EXECUTE format('ALTER TABLE gomar.%I ADD CONSTRAINT %I FOREIGN KEY(%s) REFERENCES gomar.%I(%s)%s',
            fk.relation,fk.name,old_columns,fk.parent,columns,fk.options);
    END LOOP;
END;
$$;
