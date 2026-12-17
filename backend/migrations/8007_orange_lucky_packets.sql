-- Orange 特有：红包和用户领取记录。删除展示用的余额流水不能恢复领取资格。
CREATE TABLE IF NOT EXISTS orange_lucky_packets (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(35) NOT NULL UNIQUE,
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    shares INTEGER NOT NULL CHECK (shares > 0),
    remaining_cents BIGINT NOT NULL,
    remaining INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '24 hours',
    CHECK (remaining BETWEEN 0 AND shares),
    CHECK (remaining_cents BETWEEN remaining AND total_cents),
    CHECK ((remaining = 0) = (remaining_cents = 0))
);

CREATE TABLE IF NOT EXISTS orange_lucky_claims (
    packet_id BIGINT NOT NULL REFERENCES orange_lucky_packets(id),
    user_id BIGINT NOT NULL,
    cents BIGINT NOT NULL CHECK (cents > 0),
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (packet_id, user_id)
);
