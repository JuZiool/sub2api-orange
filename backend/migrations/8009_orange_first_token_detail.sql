-- Orange 特有：仅为采集到的 HTTP 流式用量保留明细。随原用量清理，不回填历史。
CREATE TABLE IF NOT EXISTS orange_first_token_detail (
    usage_log_id BIGINT PRIMARY KEY REFERENCES usage_logs(id) ON DELETE CASCADE,
    first_token_ms INTEGER NOT NULL CHECK (first_token_ms >= 0),
    prepare_ms INTEGER,
    connection_ms INTEGER,
    write_ms INTEGER,
    headers_ms INTEGER,
    output_ms INTEGER,
    request_bytes BIGINT,
    sent_bytes BIGINT,
    request_encoding TEXT NOT NULL,
    response_encoding TEXT NOT NULL,
    protocol TEXT NOT NULL,
    reused BOOLEAN,
    other_in_flight INTEGER NOT NULL,
    switches INTEGER NOT NULL,
    attempts INTEGER NOT NULL
);
