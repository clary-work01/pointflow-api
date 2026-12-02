ALTER TABLE deposit_orders
    ADD COLUMN pay_method    VARCHAR(32)     NULL AFTER amount,
    ADD COLUMN channel_id    BIGINT UNSIGNED NULL AFTER pay_method,
    ADD COLUMN merchant_id   BIGINT UNSIGNED NULL AFTER channel_id,
    ADD COLUMN provider_code VARCHAR(32)     NULL AFTER merchant_id,
    ADD COLUMN channel_fee   DECIMAL(20,4)   NULL     COMMENT '支付商收的手續費（平台成本，不扣會員）' AFTER paid_amount,
    ADD COLUMN pay_url       VARCHAR(2048)   NULL     COMMENT '付款連結，會員重整頁面可以再開' AFTER channel_ref_no,
    ADD COLUMN expired_at    DATETIME(3)     NULL     COMMENT '超過這個時間由排程反查後關單' AFTER pay_url,
    ADD COLUMN paid_at       DATETIME(3)     NULL AFTER expired_at,
    
    -- 同一個商戶號的同一筆支付商流水，只能入帳到一張單（防止一筆錢被灌到兩張單）
    ADD UNIQUE KEY uk_merchant_ref (merchant_id, channel_ref_no),
    -- 對帳：按商戶號、按日期跟支付商後台的帳單比
    ADD KEY idx_merchant_created (merchant_id, created_at),
    -- 超時排程用
    ADD KEY idx_status_expired_at (status, expired_at);
