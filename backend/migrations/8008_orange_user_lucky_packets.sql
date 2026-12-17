-- Orange 特有：旧红包由管理员发放，用户红包在创建事务中全额扣款。
ALTER TABLE orange_lucky_packets
    ADD COLUMN sender_id BIGINT,
    ADD COLUMN request_key_hash CHAR(64),
    ADD COLUMN refunded_cents BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN refunded_shares INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN refunded_at TIMESTAMPTZ,
    ADD CONSTRAINT orange_packet_sender CHECK ((sender_id IS NULL) = (request_key_hash IS NULL)),
    ADD CONSTRAINT orange_packet_return CHECK (
        (refunded_at IS NULL AND refunded_cents = 0 AND refunded_shares = 0)
        OR (refunded_at IS NOT NULL AND sender_id IS NOT NULL AND remaining = 0
            AND refunded_cents BETWEEN refunded_shares AND total_cents
            AND refunded_shares BETWEEN 1 AND shares)
    );

CREATE UNIQUE INDEX orange_packet_request ON orange_lucky_packets(sender_id, request_key_hash)
    WHERE sender_id IS NOT NULL;
CREATE INDEX orange_packet_sent ON orange_lucky_packets(sender_id, created_at DESC)
    WHERE sender_id IS NOT NULL;
CREATE INDEX orange_packet_expiry ON orange_lucky_packets(expires_at, id)
    WHERE sender_id IS NOT NULL AND remaining > 0 AND refunded_at IS NULL;
