CREATE TABLE IF NOT EXISTS urls (
    short_code text        PRIMARY KEY,
    long_url   text        NOT NULL,
    clicks     bigint      NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);
