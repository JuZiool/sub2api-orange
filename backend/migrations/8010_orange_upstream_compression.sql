-- Orange 特有：每种实际出站接口只保留当前目标，禁止复用旧站点的测试授权。
CREATE TABLE IF NOT EXISTS orange_upstream_compression (
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL CHECK (endpoint IN ('responses', 'chat', 'messages')),
    target TEXT NOT NULL,
    credential_revision TEXT NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0),
    mode TEXT NOT NULL CHECK (mode IN ('inherit','off','auto','zstd','gzip')),
    results JSONB NOT NULL DEFAULT '{}',
    PRIMARY KEY (account_id, endpoint)
);

ALTER TABLE orange_first_token_detail
    ADD COLUMN IF NOT EXISTS compression_us BIGINT,
    ADD COLUMN IF NOT EXISTS compression_reason TEXT,
    ADD COLUMN IF NOT EXISTS compression_verified BOOLEAN;
