ALTER TABLE mcp_proposal_session_actions DROP CONSTRAINT mcp_proposal_session_actions_session_id_fkey;

ALTER TABLE mcp_proposal_sessions ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('mcp_proposal_sessions', id)) STORED;
ALTER TABLE mcp_proposal_sessions ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE mcp_proposal_sessions
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT mcp_proposal_sessions_pkey,
    ADD CONSTRAINT mcp_proposal_sessions_pkey PRIMARY KEY (record_id),
    ADD CONSTRAINT mcp_proposal_sessions_legacy_id_key UNIQUE (id),
    ADD CONSTRAINT mcp_proposal_sessions_paired_key UNIQUE (record_id, id),
    ADD CONSTRAINT mcp_proposal_sessions_scope_record_key UNIQUE (record_id, id, actor_id, entity_id, outlet_id);

ALTER TABLE mcp_wiki_proposal_tokens ADD COLUMN record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('mcp_wiki_proposal_tokens', id)) STORED;
ALTER TABLE mcp_wiki_proposal_tokens ALTER COLUMN record_id DROP EXPRESSION;
ALTER TABLE mcp_wiki_proposal_tokens
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN record_id SET DEFAULT gomar.new_record_uuid(),
    DROP CONSTRAINT mcp_wiki_proposal_tokens_pkey,
    ADD CONSTRAINT mcp_wiki_proposal_tokens_pkey PRIMARY KEY (record_id),
    ADD CONSTRAINT mcp_wiki_proposal_tokens_legacy_id_key UNIQUE (id),
    ADD CONSTRAINT mcp_wiki_proposal_tokens_scope_record_key UNIQUE (record_id, id, actor_id, entity_id, outlet_id, purpose);

CREATE FUNCTION gomar.fill_proposal_session_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.session_record_id IS NULL THEN
        SELECT s.record_id INTO NEW.session_record_id FROM gomar.mcp_proposal_sessions s WHERE s.id=NEW.session_id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION gomar.fill_proposal_token_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.token_record_id IS NULL THEN
        SELECT t.record_id INTO NEW.token_record_id FROM gomar.mcp_wiki_proposal_tokens t WHERE t.id=NEW.token_id;
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE mcp_proposal_session_actions ADD COLUMN session_record_id UUID GENERATED ALWAYS AS
    (gomar.legacy_record_uuid('mcp_proposal_sessions', session_id)) STORED;
ALTER TABLE mcp_proposal_session_actions ALTER COLUMN session_record_id DROP EXPRESSION;
ALTER TABLE mcp_proposal_session_actions
    ALTER COLUMN session_record_id SET NOT NULL,
    ADD CONSTRAINT mcp_proposal_session_actions_paired_key UNIQUE (session_record_id, session_id, action),
    ADD CONSTRAINT mcp_proposal_session_actions_record_fkey FOREIGN KEY (session_record_id, session_id)
        REFERENCES mcp_proposal_sessions(record_id, id) ON DELETE CASCADE;
CREATE TRIGGER fill_proposal_session_record_id BEFORE INSERT ON mcp_proposal_session_actions
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_proposal_session_record_id();

DO $$
DECLARE
    relation TEXT;
    old_fk TEXT;
BEGIN
    FOREACH relation IN ARRAY ARRAY[
        'mcp_document_edit_proposals', 'mcp_document_number_proposals',
        'mcp_document_point_of_sale_proposals', 'mcp_document_review_proposals',
        'mcp_outlet_display_label_proposals',
        'mcp_pos_catalog_proposals', 'mcp_pos_create_proposals', 'mcp_pos_rename_proposals',
        'mcp_reconciliation_draft_proposals',
        'mcp_reservation_cancel_proposals', 'mcp_reservation_confirm_proposals',
        'mcp_reservation_policy_notice_proposals', 'mcp_reservation_slot_add_proposals', 'mcp_reservation_table_add_proposals',
        'mcp_stock_adjustment_proposals', 'mcp_stock_minimum_proposals', 'mcp_stock_product_setup_proposals',
        'mcp_stock_tracking_proposals', 'mcp_supplier_legal_name_proposals'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN session_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''mcp_proposal_sessions'', session_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN session_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN session_record_id SET NOT NULL,
            ADD CONSTRAINT session_record_scope_fkey FOREIGN KEY (session_record_id, session_id, actor_id, entity_id, outlet_id)
                REFERENCES gomar.mcp_proposal_sessions(record_id, id, actor_id, entity_id, outlet_id) ON DELETE CASCADE,
            ADD CONSTRAINT session_record_action_fkey FOREIGN KEY (session_record_id, session_id, action)
                REFERENCES gomar.mcp_proposal_session_actions(session_record_id, session_id, action) ON DELETE CASCADE', relation);
        FOR old_fk IN SELECT conname FROM pg_constraint
            WHERE contype='f' AND conrelid=format('gomar.%I',relation)::regclass
                AND confrelid IN ('gomar.mcp_proposal_sessions'::regclass,'gomar.mcp_proposal_session_actions'::regclass)
                AND conname NOT IN ('session_record_scope_fkey','session_record_action_fkey')
        LOOP
            EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', relation, old_fk);
        END LOOP;
        EXECUTE format('CREATE TRIGGER fill_proposal_session_record_id BEFORE INSERT ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_proposal_session_record_id()', relation);
    END LOOP;

    FOREACH relation IN ARRAY ARRAY[
        'mcp_document_draft_proposals', 'mcp_stock_receipt_proposals', 'mcp_wiki_edit_proposals', 'mcp_wiki_proposals'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN token_record_id UUID GENERATED ALWAYS AS
            (gomar.legacy_record_uuid(''mcp_wiki_proposal_tokens'', token_id)) STORED', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN token_record_id DROP EXPRESSION', relation);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN token_record_id SET NOT NULL,
            ADD CONSTRAINT token_record_scope_fkey FOREIGN KEY (token_record_id, token_id, actor_id, entity_id, outlet_id, purpose)
                REFERENCES gomar.mcp_wiki_proposal_tokens(record_id, id, actor_id, entity_id, outlet_id, purpose) ON DELETE CASCADE', relation);
        FOR old_fk IN SELECT conname FROM pg_constraint
            WHERE contype='f' AND conrelid=format('gomar.%I',relation)::regclass
                AND confrelid='gomar.mcp_wiki_proposal_tokens'::regclass AND conname<>'token_record_scope_fkey'
        LOOP
            EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', relation, old_fk);
        END LOOP;
        EXECUTE format('CREATE TRIGGER fill_proposal_token_record_id BEFORE INSERT ON %I
            FOR EACH ROW EXECUTE FUNCTION gomar.fill_proposal_token_record_id()', relation);
    END LOOP;
END;
$$;

ALTER TABLE mcp_proposal_session_actions
    DROP CONSTRAINT mcp_proposal_session_actions_pkey,
    ADD CONSTRAINT mcp_proposal_session_actions_pkey PRIMARY KEY (session_record_id, action),
    ADD CONSTRAINT mcp_proposal_session_actions_legacy_key UNIQUE (session_id, action);
