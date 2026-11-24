CREATE TABLE IF NOT EXISTS wallet_txns(
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    wallet_id       BIGINT UNSIGNED NOT NULL,
    member_id       BIGINT UNSIGNED NOT NULL COMMENT '冗餘，方便查會員帳變',
    biz_type        VARCHAR(32)     NOT NULL COMMENT 'deposit / withdraw_freeze / withdraw_settle / withdraw_reject / manual_adjust / bet / payout ...',
    biz_id          VARCHAR(32)     NOT NULL COMMENT '業務單號',
    balance_change  DECIMAL(20,4)   NOT NULL COMMENT '可用餘額變動，正=入 負=出',
    balance_after   DECIMAL(20,4)   NOT NULL,
    frozen_change   DECIMAL(20,4)   NOT NULL COMMENT '凍結變動',
    frozen_after    DECIMAL(20,4)   NOT NULL,
    remark          VARCHAR(255)    NOT NULL DEFAULT '',
    created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_biz (biz_type, biz_id),
    -- 給會員帳變紀錄做 cursor pagination 用（WHERE member_id=? AND id<? ORDER BY id DESC）
    KEY idx_member_id (member_id, id), 
    -- 給每日對帳、報表按時間撈資料用
    KEY idx_created_at (created_at)
);