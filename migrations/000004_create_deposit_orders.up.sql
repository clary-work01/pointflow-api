CREATE TABLE IF NOT EXISTS deposit_orders(
    id              BIGINT UNSIGNED AUTO_INCREMENT,
    order_no        VARCHAR(32)     NOT NULL,       -- = wallet biz_id，長度要一致
    member_id       BIGINT UNSIGNED NOT NULL,
    status          VARCHAR(16)     NOT NULL DEFAULT 'pending',
    currency        CHAR(3)         NOT NULL,       -- 長度請對齊 wallets.currency
    amount          DECIMAL(20,4)   NOT NULL,       -- 申請金額
    paid_amount     DECIMAL(20,4)   NULL,           -- 回調實際金額；pending 時為 NULL
    channel_ref_no  VARCHAR(64)     NULL,           -- 金流方單號
    created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_order_no (order_no),
    KEY idx_member_id (member_id, id),
    -- 做「pending 超時關單」的排程
    KEY idx_status_created_at (status, created_at),
    CONSTRAINT chk_amount_positive CHECK (amount > 0)
);