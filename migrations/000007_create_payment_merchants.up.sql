CREATE TABLE IF NOT EXISTS payment_merchants(
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    provider_id     BIGINT UNSIGNED NOT NULL,
    merchant_no     VARCHAR(64)     NOT NULL COMMENT '支付商給我們的商戶號',
    name            VARCHAR(64)     NOT NULL COMMENT '後台顯示用，例如 demopay-A',
    -- 每家要的金鑰都不一樣（MD5 key / RSA 私鑰 / 平台公鑰 / app_id…），
    -- 所以存成「加密後的 JSON」，由各 adapter 自己解析，不用每接一家就加欄位
    credentials_enc TEXT            NOT NULL,
    key_version     SMALLINT        NOT NULL DEFAULT 1 COMMENT '加密主金鑰版本，換 key 用',
    status          VARCHAR(16)     NOT NULL DEFAULT 'enabled',
    remark          VARCHAR(255)    NOT NULL DEFAULT '',
    created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_provider_merchant (provider_id, merchant_no)
);