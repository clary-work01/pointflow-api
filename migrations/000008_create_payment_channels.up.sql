CREATE TABLE IF NOT EXISTS payment_channels(
    id                      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    merchant_id             BIGINT UNSIGNED NOT NULL,
    provider_id             BIGINT UNSIGNED NOT NULL COMMENT '冗餘，報表 / 篩選用',
    direction               VARCHAR(16)     NOT NULL COMMENT 'deposit / withdraw',
    pay_method              VARCHAR(32)     NOT NULL COMMENT '我們自己的支付方式：bank_card / alipay / wechat / usdt_trc20',
    provider_channel_code   VARCHAR(32)     NOT NULL COMMENT '支付商那邊的產品代碼，例如 8001',
    name                    VARCHAR(64)     NOT NULL,
    currency                CHAR(3)         NOT NULL,
    fee_rate                DECIMAL(8,6)    NOT NULL DEFAULT 0 COMMENT '支付商收我們的費率，0.015 = 1.5%',
    fee_fixed               DECIMAL(20,4)   NOT NULL DEFAULT 0 COMMENT '每筆固定手續費',
    min_amount              DECIMAL(20,4)   NOT NULL,
    max_amount              DECIMAL(20,4)   NOT NULL,
    daily_limit             DECIMAL(20,4)   NULL     COMMENT '每日成功金額上限，NULL=不限（之後用 Redis 計數）',
    weight                  INT             NOT NULL DEFAULT 100 COMMENT '同條件多個通道時按權重分流，0=不參與',
    status                  VARCHAR(16)     NOT NULL DEFAULT 'enabled',
    created_at              DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at              DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_merchant_channel (merchant_id, direction, provider_channel_code, currency),
    -- 路由：WHERE direction=? AND currency=? AND pay_method=? AND status='enabled'
    KEY idx_route (direction, currency, pay_method, status),
    KEY idx_merchant_id (merchant_id),
    CONSTRAINT chk_pc_amount_range  CHECK (min_amount > 0 AND max_amount >= min_amount),
    CONSTRAINT chk_pc_fee           CHECK (fee_rate >= 0 AND fee_fixed >= 0 )
);