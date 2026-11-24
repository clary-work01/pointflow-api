CREATE TABLE IF NOT EXISTS wallets (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    member_id   BIGINT UNSIGNED NOT NULL,
    currency    CHAR(3)         NOT NULL DEFAULT 'TWD',
    balance     DECIMAL(20,4)   NOT NULL DEFAULT 0 COMMENT '可用餘額',
    frozen      DECIMAL(20,4)   NOT NULL DEFAULT 0 COMMENT '凍結金額(提現審核中)',
    created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_member_currency (member_id, currency),
    CONSTRAINT chk_balance_non_negative CHECK (balance >= 0),
    CONSTRAINT chk_frozen_non_negative  CHECK (frozen >= 0)
);