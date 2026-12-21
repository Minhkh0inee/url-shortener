CREATE TABLE IF NOT EXISTS urls (
    short_code text        PRIMARY KEY,
    long_url   text        NOT NULL,
    clicks     bigint      NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Hash index: lookups are exact-match only, and it has no size limit on long URLs.
CREATE INDEX IF NOT EXISTS urls_long_url_idx ON urls USING hash (long_url);
