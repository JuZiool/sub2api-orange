-- Orange 特有：入站读体包含在转发前耗时内。历史快照保持 NULL，零毫秒是有效观测。
ALTER TABLE orange_first_token_detail
    ADD COLUMN IF NOT EXISTS pre_forward_ms INTEGER,
    ADD COLUMN IF NOT EXISTS inbound_read_ms INTEGER,
    ADD COLUMN IF NOT EXISTS includes_retry BOOLEAN;

-- 只校验新增或更新的记录，避免在迁移时扫描全部历史明细。
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'orange_first_token_detail'::regclass
          AND conname = 'orange_first_token_ingress_check'
    ) THEN
        ALTER TABLE orange_first_token_detail
            ADD CONSTRAINT orange_first_token_ingress_check CHECK (
                (pre_forward_ms IS NULL OR pre_forward_ms >= 0)
                AND (inbound_read_ms IS NULL OR (
                    pre_forward_ms IS NOT NULL AND inbound_read_ms BETWEEN 0 AND pre_forward_ms
                ))
            ) NOT VALID;
    END IF;
END $$;
