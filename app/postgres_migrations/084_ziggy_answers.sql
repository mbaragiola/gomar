CREATE TABLE ziggy_answers (
    outlet uuid NOT NULL REFERENCES outlets(record_id) ON DELETE CASCADE,
    revision bigint NOT NULL,
    facts jsonb NOT NULL,
    menu text NOT NULL,
    reviewed bigint NOT NULL,
    author uuid NOT NULL REFERENCES users(record_id),
    PRIMARY KEY(outlet,revision)
);
