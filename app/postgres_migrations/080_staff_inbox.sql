-- A channel can only deposit files. It cannot post a purchase or payment.
CREATE TABLE staff_channels (
    id uuid PRIMARY KEY,
    member uuid NOT NULL,
    outlet uuid NOT NULL,
    email text NOT NULL DEFAULT '',
    alias text NOT NULL UNIQUE,
    phone text NOT NULL DEFAULT '',
    suspended boolean NOT NULL DEFAULT false,
    linked boolean NOT NULL DEFAULT false,
    challenge bytea,
    expires bigint NOT NULL DEFAULT 0,
    changed_by uuid NOT NULL REFERENCES users(record_id),
    changed_at bigint NOT NULL,
    UNIQUE(member,outlet),
    FOREIGN KEY(member,outlet) REFERENCES outlet_grants(membership_record_id,outlet_record_id) ON DELETE CASCADE,
    CHECK (phone <> '' OR email <> '')
);
CREATE UNIQUE INDEX staff_phone ON staff_channels(outlet,phone) WHERE phone <> '';
CREATE UNIQUE INDEX staff_email ON staff_channels(outlet,email) WHERE email <> '';
CREATE TABLE staff_inbox (
    id uuid PRIMARY KEY,
    outlet uuid NOT NULL REFERENCES outlets(record_id),
    member uuid NOT NULL REFERENCES memberships(record_id),
    source text NOT NULL CHECK(source IN ('email','whatsapp')),
    digest bytea NOT NULL,
    duplicate boolean NOT NULL DEFAULT false,
    conflict boolean NOT NULL DEFAULT false,
    kind text NOT NULL CHECK(kind IN ('invoice','receipt')),
    mime text NOT NULL CHECK(mime IN ('application/pdf','image/jpeg','image/png')),
    payload bytea CHECK(octet_length(payload) BETWEEN 1 AND 4194304),
    received bigint NOT NULL,
    reviewed_by uuid REFERENCES users(record_id),
    reviewed_at bigint,
    UNIQUE(outlet,digest)
);
CREATE INDEX staff_inbox_expiry ON staff_inbox(received);

-- Keep only the latest blocked event per channel. Never store unknown files.
CREATE TABLE staff_quarantine (
    outlet uuid NOT NULL REFERENCES outlets(record_id) ON DELETE CASCADE,
    source text NOT NULL CHECK(source IN ('email','whatsapp')),
    received bigint NOT NULL,
    PRIMARY KEY(outlet,source)
);
