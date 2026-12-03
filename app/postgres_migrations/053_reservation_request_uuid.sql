ALTER TABLE mcp_reservation_confirm_proposals
    DROP CONSTRAINT mcp_reservation_confirm_proposals_reservation_reference_fkey;
ALTER TABLE mcp_reservation_cancel_proposals
    DROP CONSTRAINT mcp_reservation_cancel_proposals_reservation_reference_fkey;
ALTER TABLE reservation_concierge_events
    DROP CONSTRAINT reservation_concierge_events_reservation_id_fkey;
ALTER TABLE reservation_private_contacts
    DROP CONSTRAINT reservation_private_contacts_reservation_id_outlet_id_fkey;
ALTER TABLE reservation_public_booking_keys
    DROP CONSTRAINT reservation_public_booking_keys_reservation_id_fkey;
ALTER TABLE reservation_request_policies
    DROP CONSTRAINT reservation_request_policies_request_id_fkey;

ALTER TABLE reservation_requests
    DROP CONSTRAINT reservation_requests_id_check,
    ALTER COLUMN id TYPE UUID USING id::uuid;

ALTER TABLE mcp_reservation_confirm_proposals
    ALTER COLUMN reservation_reference TYPE UUID USING reservation_reference::uuid,
    ADD CONSTRAINT mcp_reservation_confirm_proposals_reservation_reference_fkey
        FOREIGN KEY (reservation_reference) REFERENCES reservation_requests(id) ON DELETE RESTRICT;
ALTER TABLE mcp_reservation_cancel_proposals
    ALTER COLUMN reservation_reference TYPE UUID USING reservation_reference::uuid,
    ADD CONSTRAINT mcp_reservation_cancel_proposals_reservation_reference_fkey
        FOREIGN KEY (reservation_reference) REFERENCES reservation_requests(id) ON DELETE RESTRICT;
ALTER TABLE reservation_concierge_events
    ALTER COLUMN reservation_id TYPE UUID USING reservation_id::uuid,
    ADD CONSTRAINT reservation_concierge_events_reservation_id_fkey
        FOREIGN KEY (reservation_id) REFERENCES reservation_requests(id) ON DELETE CASCADE;
ALTER TABLE reservation_private_contacts
    ALTER COLUMN reservation_id TYPE UUID USING reservation_id::uuid,
    ADD CONSTRAINT reservation_private_contacts_reservation_id_outlet_id_fkey
        FOREIGN KEY (reservation_id, outlet_id) REFERENCES reservation_requests(id, outlet_id) ON DELETE CASCADE;
ALTER TABLE reservation_public_booking_keys
    ALTER COLUMN reservation_id TYPE UUID USING reservation_id::uuid,
    ADD CONSTRAINT reservation_public_booking_keys_reservation_id_fkey
        FOREIGN KEY (reservation_id) REFERENCES reservation_requests(id);
ALTER TABLE reservation_request_policies
    ALTER COLUMN request_id TYPE UUID USING request_id::uuid,
    ADD CONSTRAINT reservation_request_policies_request_id_fkey
        FOREIGN KEY (request_id) REFERENCES reservation_requests(id) ON DELETE CASCADE;
