CREATE TABLE if NOT EXISTS withdraw_orders(
    id              BIGINT UNSIGNED AUTO_INCREMENT,
    order_no        VARCHAR(32)     NOT NULL,               -- = wallet biz_id，長度要一致
    member_id       BIGINT UNSIGNED NOT NULL,

    currency        CHAR(3)         NOT NULL,               -- 長度對齊 wallets.currency
    amount          DECIMAL(20,4)   NOT NULL,               -- 凍結 / 扣款金額
    actual_amount   DECIMAL(20,4)   NOT NULL,               -- 實際要轉給會員的金額 = amount - fee
    fee             DECIMAL(20,4)   NOT NULL DEFAULT 0,

    status          VARCHAR(16)     NOT NULL DEFAULT 'pending_review', 

    -- 收款資訊：申請當下的快照。之後做綁卡，改成從綁定帳戶帶進來，欄位不用動
    bank_name       VARCHAR(64)     NOT NULL,
    account_name    VARCHAR(64)     NOT NULL,
    account_no      VARCHAR(64)     NOT NULL,

    payout_channel  VARCHAR(32)     NOT NULL DEFAULT 'manual', -- 之後接代付：xxx_pay
    payout_ref_no   VARCHAR(64)     NULL,                      -- 人工：網銀交易序號；代付：代付方單號

    reviewer_id     BIGINT UNSIGNED NULL,                      -- 審核通過的人
    reviewed_at     DATETIME(3)     NULL,
    operator_id     BIGINT UNSIGNED NULL,
    locked_at       DATETIME(3)     NULL,
    paid_at         DATETIME(3)     NULL,
    rejected_by     BIGINT UNSIGNED NULL,
    reject_reason   VARCHAR(255)    NULL,
    closed_at       DATETIME(3)     NULL,                      -- rejected / cancelled 的時間
    
    created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uk_order_no (order_no),
    -- 會員查自己的單、檢查「進行中的單」
    KEY idx_member_id (member_id, id),
    -- 後台依狀態列表（WHERE status=? AND id<? ORDER BY id DESC）
    KEY idx_status_id (status, id),
    CONSTRAINT chk_w_amount_positive        CHECK (amount > 0),
    CONSTRAINT chk_w_fee_non_negative       CHECK (fee >= 0),
    CONSTRAINT chk_w_actual_amount_positive CHECK (actual_amount > 0)
);