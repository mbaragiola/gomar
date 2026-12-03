ALTER TABLE entities ADD CONSTRAINT entities_record_id_legacy_key UNIQUE (record_id, id);
ALTER TABLE outlets ADD CONSTRAINT outlets_record_id_legacy_key UNIQUE (record_id, id);
ALTER TABLE memberships ADD CONSTRAINT memberships_record_id_legacy_key UNIQUE (record_id, id);

CREATE FUNCTION gomar.fill_entity_record_id() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.entity_record_id IS NULL THEN
        SELECT e.record_id INTO NEW.entity_record_id FROM gomar.entities e WHERE e.id = NEW.entity_id;
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE outlets ADD COLUMN entity_record_id UUID;
UPDATE outlets o SET entity_record_id=e.record_id FROM entities e WHERE e.id=o.entity_id;
ALTER TABLE outlets
    ALTER COLUMN entity_record_id SET NOT NULL,
    DROP CONSTRAINT outlets_entity_id_fkey,
    ADD CONSTRAINT outlets_entity_record_id_fkey FOREIGN KEY (entity_record_id, entity_id)
        REFERENCES entities(record_id, id);
CREATE INDEX outlets_entity_record_id ON outlets(entity_record_id);
CREATE TRIGGER outlets_fill_entity_record_id BEFORE INSERT ON outlets
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_entity_record_id();

ALTER TABLE memberships ADD COLUMN user_record_id UUID, ADD COLUMN entity_record_id UUID;
UPDATE memberships m SET user_record_id=u.record_id, entity_record_id=e.record_id
    FROM users u, entities e WHERE u.id=m.user_id AND e.id=m.entity_id;
ALTER TABLE memberships
    ALTER COLUMN user_record_id SET NOT NULL,
    ALTER COLUMN entity_record_id SET NOT NULL,
    DROP CONSTRAINT memberships_user_id_fkey,
    DROP CONSTRAINT memberships_entity_id_fkey,
    ADD CONSTRAINT memberships_user_record_id_fkey FOREIGN KEY (user_record_id, user_id)
        REFERENCES users(record_id, id),
    ADD CONSTRAINT memberships_entity_record_id_fkey FOREIGN KEY (entity_record_id, entity_id)
        REFERENCES entities(record_id, id),
    ADD CONSTRAINT memberships_user_entity_record_key UNIQUE (user_record_id, entity_record_id);
CREATE INDEX memberships_entity_record_id ON memberships(entity_record_id);
CREATE TRIGGER memberships_fill_user_record_id BEFORE INSERT ON memberships
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_auth_user_record_id();
CREATE TRIGGER memberships_fill_entity_record_id BEFORE INSERT ON memberships
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_entity_record_id();

CREATE FUNCTION gomar.fill_outlet_grant_record_ids() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.membership_record_id IS NULL THEN
        SELECT m.record_id INTO NEW.membership_record_id FROM gomar.memberships m WHERE m.id = NEW.membership_id;
    END IF;
    IF NEW.outlet_record_id IS NULL THEN
        SELECT o.record_id INTO NEW.outlet_record_id FROM gomar.outlets o WHERE o.id = NEW.outlet_id;
    END IF;
    RETURN NEW;
END;
$$;

ALTER TABLE outlet_grants ADD COLUMN membership_record_id UUID, ADD COLUMN outlet_record_id UUID;
UPDATE outlet_grants g SET membership_record_id=m.record_id, outlet_record_id=o.record_id
    FROM memberships m, outlets o WHERE m.id=g.membership_id AND o.id=g.outlet_id;
ALTER TABLE outlet_grants
    ALTER COLUMN membership_record_id SET NOT NULL,
    ALTER COLUMN outlet_record_id SET NOT NULL,
    DROP CONSTRAINT outlet_grants_membership_id_fkey,
    DROP CONSTRAINT outlet_grants_outlet_id_fkey,
    DROP CONSTRAINT outlet_grants_pkey,
    ADD CONSTRAINT outlet_grants_pkey PRIMARY KEY (membership_record_id, outlet_record_id),
    ADD CONSTRAINT outlet_grants_legacy_key UNIQUE (membership_id, outlet_id),
    ADD CONSTRAINT outlet_grants_membership_record_id_fkey FOREIGN KEY (membership_record_id, membership_id)
        REFERENCES memberships(record_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT outlet_grants_outlet_record_id_fkey FOREIGN KEY (outlet_record_id, outlet_id)
        REFERENCES outlets(record_id, id);
CREATE INDEX outlet_grants_outlet_record_id ON outlet_grants(outlet_record_id);
CREATE TRIGGER outlet_grants_fill_record_ids BEFORE INSERT ON outlet_grants
    FOR EACH ROW EXECUTE FUNCTION gomar.fill_outlet_grant_record_ids();
