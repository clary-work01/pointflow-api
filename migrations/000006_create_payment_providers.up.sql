CREATE TABLE IF NOT EXISTS payment_providers(
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    code            VARCHAR(32)     NOT NULL,
    name            VARCHAR(64)     NOT NULL,
    status          VARCHAR(16)     NOT NULL DEFAULT 'enabled',
    api_base_url    VARCHAR(255)    NOT NULL,
    callback_ips    VARCHAR(1024)   NOT NULL DEFAULT '' COMMENT '回調 IP 白名單，逗號分隔，可放 CIDR；空字串=不檢查',
    remark          VARCHAR(255)    NOT NULL DEFAULT '',
    created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),


    PRIMARY KEY (id),
    UNIQUE KEY uk_code (code)
);