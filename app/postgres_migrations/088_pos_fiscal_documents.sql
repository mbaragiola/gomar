-- One immutable reservation per check, including after its sale is linked.
-- Scope and amount come from the immutable check, never the current table slot.
CREATE TABLE pos_fiscal_attempts (
    check_record_id uuid PRIMARY KEY REFERENCES pos_table_checks(record_id),
    issuer text NOT NULL CHECK (issuer ~ '^fixture-[a-z][a-z0-9-]{0,39}$'),
    point integer NOT NULL CHECK (point BETWEEN 1 AND 99999),
    document_type integer NOT NULL CHECK (document_type > 0),
    number integer NOT NULL CHECK (number BETWEEN 1 AND 99999999),
    issue_date date NOT NULL,
    UNIQUE (issuer, point, document_type, number)
);
CREATE TABLE pos_fiscal_authorizations (
    check_record_id uuid PRIMARY KEY REFERENCES pos_fiscal_attempts(check_record_id),
    code text NOT NULL CHECK (code ~ '^[0-9]{14}$' AND code <> '00000000000000'),
    expires_on date NOT NULL
);
CREATE TRIGGER pos_fiscal_attempts_immutable BEFORE UPDATE OR DELETE ON pos_fiscal_attempts
    FOR EACH ROW EXECUTE FUNCTION gomar.gomar_reject_history_mutation();
CREATE TRIGGER pos_fiscal_authorizations_immutable BEFORE UPDATE OR DELETE ON pos_fiscal_authorizations
    FOR EACH ROW EXECUTE FUNCTION gomar.gomar_reject_history_mutation();
