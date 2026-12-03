-- Older authentication callers can still supply the numeric account ID.
-- Both keys must refer to the same user when the UUID is supplied explicitly.
CREATE FUNCTION gomar.fill_auth_user_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.user_record_id IS NULL THEN
        SELECT u.record_id INTO NEW.user_record_id FROM gomar.users u WHERE u.id = NEW.user_id;
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE sessions ADD COLUMN user_record_id UUID;
UPDATE sessions s SET user_record_id=u.record_id FROM users u WHERE u.id=s.user_id;
ALTER TABLE sessions
    ALTER COLUMN user_record_id SET NOT NULL,
    DROP CONSTRAINT sessions_user_id_fkey,
    ADD CONSTRAINT sessions_user_record_id_fkey FOREIGN KEY (user_record_id, user_id)
        REFERENCES users(record_id, id) ON DELETE CASCADE;
CREATE INDEX sessions_user_record_id ON sessions(user_record_id);
CREATE TRIGGER sessions_fill_user_record_id BEFORE INSERT ON sessions
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_auth_user_record_id();

ALTER TABLE admin_recovery_sessions ADD COLUMN user_record_id UUID;
UPDATE admin_recovery_sessions s SET user_record_id=u.record_id FROM users u WHERE u.id=s.user_id;
ALTER TABLE admin_recovery_sessions
    ALTER COLUMN user_record_id SET NOT NULL,
    DROP CONSTRAINT admin_recovery_sessions_user_id_fkey,
    ADD CONSTRAINT admin_recovery_sessions_user_record_id_fkey FOREIGN KEY (user_record_id, user_id)
        REFERENCES users(record_id, id) ON DELETE CASCADE;
CREATE INDEX admin_recovery_sessions_user_record_id ON admin_recovery_sessions(user_record_id);
CREATE TRIGGER admin_recovery_sessions_fill_user_record_id BEFORE INSERT ON admin_recovery_sessions
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_auth_user_record_id();

ALTER TABLE provider_identities ADD COLUMN user_record_id UUID;
UPDATE provider_identities i SET user_record_id=u.record_id FROM users u WHERE u.id=i.user_id;
ALTER TABLE provider_identities
    ALTER COLUMN user_record_id SET NOT NULL,
    DROP CONSTRAINT provider_identities_user_id_fkey,
    ADD CONSTRAINT provider_identities_user_record_id_fkey FOREIGN KEY (user_record_id, user_id)
        REFERENCES users(record_id, id) ON DELETE RESTRICT;
ALTER TABLE provider_identities ADD CONSTRAINT provider_identities_user_record_id_key UNIQUE (user_record_id);
CREATE TRIGGER provider_identities_fill_user_record_id BEFORE INSERT ON provider_identities
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_auth_user_record_id();
