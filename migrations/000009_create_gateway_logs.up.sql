CREATE TABLE IF NOT EXISTS payment_gateway_logs (
    id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    provider_code  VARCHAR(32)     NOT NULL,
    merchant_id    BIGINT UNSIGNED NOT NULL,
    kind           VARCHAR(32)     NOT NULL COMMENT 'deposit_create / deposit_query / deposit_notify / payout_create / payout_query / payout_notify',
    order_no       VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '回調驗簽失敗時可能拿不到',
    url            VARCHAR(512)    NOT NULL DEFAULT '',
    request_body   TEXT            NULL,
    response_body  TEXT            NULL,
    http_status    SMALLINT        NOT NULL DEFAULT 0,
    duration_ms    INT             NOT NULL DEFAULT 0,
    client_ip      VARCHAR(45)     NOT NULL DEFAULT '' COMMENT '回調來源 IP',
    error          VARCHAR(512)    NOT NULL DEFAULT '',
    created_at     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_order_no (order_no),
    KEY idx_created_at (created_at)   -- 定期清（例如保留 180 天），量大再改成按月 partition
);