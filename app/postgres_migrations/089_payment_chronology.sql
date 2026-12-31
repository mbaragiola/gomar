-- Accept only ISO timestamps with an explicit UTC designator or numeric
-- offset. Pin the parser settings so the index key is session-independent.
-- Keep fractions separate: timestamptz alone rounds to microseconds.
CREATE FUNCTION gomar.payment_epoch(stamp text) RETURNS numeric
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
SET DateStyle = 'ISO, YMD'
SET TimeZone = 'UTC'
AS $$
    SELECT CASE
        WHEN stamp ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$'
            AND pg_input_is_valid(stamp, 'timestamptz')
        THEN extract(epoch FROM regexp_replace(stamp, '[.][0-9]+', '')::timestamptz)
            + coalesce(substring(stamp FROM '[.][0-9]+')::numeric, 0)
    END
$$;

CREATE INDEX ap_payments_chronology
    ON ap_payments(entity_id, gomar.payment_epoch(created_at) DESC NULLS LAST, id DESC);
