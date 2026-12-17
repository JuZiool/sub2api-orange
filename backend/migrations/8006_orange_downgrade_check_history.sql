-- Orange 特有：只保存分组检测摘要，不落库题目、答案、账号或上游错误。
CREATE TABLE IF NOT EXISTS orange_downgrade_check_history (
    group_id BIGINT NOT NULL,
    round_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    model TEXT NOT NULL,
    effort TEXT NOT NULL,
    manual BOOLEAN NOT NULL,
    total INTEGER NOT NULL,
    passed INTEGER NOT NULL,
    errors INTEGER NOT NULL,
    PRIMARY KEY (group_id, round_at)
);
CREATE INDEX IF NOT EXISTS orange_downgrade_history_expiry
    ON orange_downgrade_check_history (round_at);
