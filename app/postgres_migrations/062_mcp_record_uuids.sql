-- The review URLs still resolve the numeric alias. Neither the proposal's
-- client request ID nor any login, review or bearer credential is rewritten.
DO $$
DECLARE
    relation TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY[
        'mcp_read_tokens',
        'mcp_document_draft_proposals', 'mcp_document_edit_proposals',
        'mcp_document_number_proposals', 'mcp_document_point_of_sale_proposals', 'mcp_document_review_proposals',
        'mcp_outlet_display_label_proposals',
        'mcp_pos_catalog_proposals', 'mcp_pos_create_proposals', 'mcp_pos_rename_proposals',
        'mcp_reconciliation_draft_proposals',
        'mcp_reservation_cancel_proposals', 'mcp_reservation_confirm_proposals',
        'mcp_reservation_policy_notice_proposals', 'mcp_reservation_slot_add_proposals', 'mcp_reservation_table_add_proposals',
        'mcp_stock_adjustment_proposals', 'mcp_stock_minimum_proposals', 'mcp_stock_product_setup_proposals',
        'mcp_stock_receipt_proposals', 'mcp_stock_tracking_proposals',
        'mcp_supplier_legal_name_proposals', 'mcp_wiki_edit_proposals', 'mcp_wiki_proposals'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(%L, id)) STORED', relation, relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN record_id SET NOT NULL,
            ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(), DROP CONSTRAINT %I,
            ADD CONSTRAINT %I UNIQUE(id), ADD CONSTRAINT %I PRIMARY KEY(record_id)',
            relation, relation || '_pkey', relation || '_legacy_id_key', relation || '_pkey');
    END LOOP;
END;
$$;
