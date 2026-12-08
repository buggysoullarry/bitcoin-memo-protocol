CREATE TABLE IF NOT EXISTS bmp_records (
    id text COLLATE "C" PRIMARY KEY,
    network text NOT NULL,
    txid text NOT NULL,
    vout bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    record jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS bmp_tx ON bmp_records (network, txid, id);
CREATE INDEX IF NOT EXISTS bmp_output ON bmp_records (network, txid, vout, id);
CREATE INDEX IF NOT EXISTS bmp_expiry ON bmp_records (expires_at);
