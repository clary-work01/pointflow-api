package deposit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/payment"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	maxOrderNoAttempts = 3
	depositTTL         = 15 * time.Minute
)

type PaymentService interface {
	SelectDepositChannel(ctx context.Context, currency, payMethod string, amount decimal.Decimal) (*payment.Channel, error)
	CreateDeposit(ctx context.Context, ch *payment.Channel, req payment.DepositRequest) (*payment.DepositResult, error)
}

type Service struct {
	db      *gorm.DB // 只用來開交易、或傳給 repo 做非交易的讀取
	repo    *Repo
	wallet  *wallet.Service
	member  *member.Service
	payment PaymentService
}

func NewService(db *gorm.DB, repo *Repo, w *wallet.Service, m *member.Service, p PaymentService) *Service {
	return &Service{db: db, repo: repo, wallet: w, member: m, payment: p}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Order, error) {
	// 1. 驗證金額：> 0、最多 4 位小數（wallet.ValidAmount）不然 DB 會默默四捨五入
	if !wallet.ValidAmount(in.Amount) {
		return nil, ErrInvalidAmount
	}

	// 2. 會員是否 active
	if err := s.member.EnsureActive(ctx, in.MemberID); err != nil {
		return nil, fmt.Errorf("check member: %w", err)
	}

	// 3. 錢包是否存在
	//    找不到 → ErrCurrencyNotSupported（4xx，使用者選錯幣別）
	// 在 deposit 這層把 ErrWalletNotFound 轉成自己的語意：
	// 建單時找不到錢包 = 使用者選了不支援的幣別（4xx）
	// 回調時找不到錢包 = 資料出問題（5xx），兩者不能共用同一個對應
	if err := s.wallet.EnsureExists(ctx, in.MemberID, in.Currency); err != nil {
		if errors.Is(err, wallet.ErrWalletNotFound) {
			return nil, ErrCurrencyNotSupported
		}
		return nil, fmt.Errorf("check wallet: %w", err)
	}

	// 4. 選通道（ErrNoAvailableChannel → 4xx：這個金額 / 方式目前沒有可用通道）
	ch, err := s.payment.SelectDepositChannel(ctx, in.Currency, in.PayMethod, in.Amount)
	if err != nil {
		return nil, fmt.Errorf("select channel: %w", err)
	}

	// 5. 建單（撞號重試照舊，只是多帶通道資訊） 產生 order_no，insert status=pending
	//    撞號 → 重試，最多 3 次；3 次都撞 → 當成 bug，回 500
	// 撞號處理：UNIQUE 鍵加上重試
	// 連續撞號 3 次幾乎不可能發生， 真的發生的話，多半是隨機數或 encoding 寫錯了，所以要當成非預期錯誤，回 500 並 log ERROR，不要繼續重試
	var o *Order
	for range maxOrderNoAttempts {
		// 每次重試都用新的 struct，避免上一輪失敗留下的欄位（ID、時間）被帶進來
		now := time.Now()
		expiredAt := now.Add(depositTTL)
		cand := &Order{
			OrderNo:      newOrderNo(now),
			MemberID:     in.MemberID,
			Currency:     in.Currency,
			Amount:       in.Amount,
			Status:       StatusPending,
			PayMethod:    &in.PayMethod,
			ChannelID:    &ch.ID,
			MerchantID:   &ch.MerchantID,
			ProviderCode: &ch.ProviderCode,
			ChannelFee:   decimal.NewNullDecimal(ch.Fee(in.Amount)),
			ExpiredAt:    &expiredAt,
		}
		err := s.repo.insert(s.db.WithContext(ctx), cand)
		if errors.Is(err, ErrDuplicateOrderNo) {
			continue
		}
		if err != nil {
			return nil, err
		}

		o = cand
		break
	}
	if o == nil {
		return nil, fmt.Errorf("create deposit order: %d attempts: %w", maxOrderNoAttempts, ErrDuplicateOrderNo)
	}

	// 6. 呼叫支付商下單：一定要在 DB 交易「外面」，不能拿著連線 / 鎖去等外部 HTTP
	// 會員中途斷線也要把這次呼叫做完，不然會變成「不知道對方有沒有建單」
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	res, err := s.payment.CreateDeposit(pctx, ch, payment.DepositRequest{
		OrderNo:  o.OrderNo,
		MemberID: o.MemberID,
		Amount:   o.Amount,
		Currency: o.Currency,
		ClientIP: in.ClientIP,
	})
	if err != nil {
		if payment.IsDefinitiveFailure(err) {
			// 確定對方沒建單 → 直接關單
			if mErr := s.repo.markFailed(s.db.WithContext(pctx), o.ID); mErr != nil {
				return nil, fmt.Errorf("mark failed after provider rejected (%v): %w", err, mErr)
			}
		}
		// timeout / 5xx：不知道對方有沒有建單 → 保持 pending，
		// 交給超時排程反查後再決定，回調如果晚到，pending 的單還是能正常入帳
		return nil, fmt.Errorf("create provider order: %w", err)
	}
	// 7. 存付款連結
	if err := s.repo.setPayURL(s.db.WithContext(pctx), o.ID, res.PayURL); err != nil {
		return nil, err
	}
	o.PayURL = &res.PayURL
	return o, nil
}

// Get 查自己的單。別人的單也回 ErrOrderNotFound（404），
// 不回 403，因為 403 等於告訴對方「這個單號存在」。
func (s *Service) Get(ctx context.Context, memberID int64, orderNo string) (*Order, error) {
	o, err := s.repo.findByOrderNo(s.db.WithContext(ctx), memberID, orderNo)
	if err != nil {
		return nil, err
	}

	return o, nil
}

// 金流回調入帳
func (s *Service) Confirm(ctx context.Context, in ConfirmInput) error {
	// 開交易：
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. FOR UPDATE 鎖單（找不到 → ErrOrderNotFound）
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		// 2. 依狀態分流：
		//    success → 內容相同 = 重送，回成功（冪等）
		//            → 內容不同 = ErrCallbackConflict，告警轉人工
		//    failed  → ErrInvalidStatus
		//    pending → 往下走
		switch o.Status {
		case StatusSuccess:
			// 這裡拿著行鎖讀到的一定是最新狀態，所以併發的回調也會走到這裡
			if sameCallback(o, in) {
				return nil // 真的是重送 → 已經入帳過，直接回成功，讓金流方停止重送。
			}
			// 同一張單收到內容不同的成功回調：可能是會員重複付款或金流方出錯，必須告警、人工處理
			return fmt.Errorf("%w: order=%s stored_ref=%s got_ref=%s stored_paid=%s got_paid=%s",
				ErrCallbackConflict,
				o.OrderNo,
				derefOr(o.ChannelRefNo, "<nil>"),
				in.ChannelRefNo,
				o.PaidAmount.Decimal.String(),
				in.PaidAmount.String(),
			)

		case StatusPending:
		default:
			return ErrInvalidStatus
		}

		// 3. 金額比對：paid != amount → ErrAmountMismatch（先拒絕，之後可改轉人工）
		if !in.PaidAmount.Equal(o.Amount) { // 一定要用 Equal，不能用 ==
			return ErrAmountMismatch // 目前的規則：金額不符就拒絕，之後可以改成轉人工審核
		}

		// 4. wallet.Apply：bal +paid，biz=deposit，biz_id=order_no
		//    （uk_biz 是最後一道防線，防重複入帳）
		if _, err := s.wallet.Apply(ctx, tx, wallet.Change{
			MemberID:      o.MemberID,
			Currency:      o.Currency,
			BalanceChange: in.PaidAmount,
			FrozenChange:  decimal.Zero,
			BizType:       wallet.BizDeposit,
			BizID:         o.OrderNo,
		}); err != nil {
			return fmt.Errorf("apply wallet: %w", err)
		}

		// 5. 更新單據：status=success、paid_amount、channel_ref_no
		return s.repo.markSuccess(tx, o.ID, in.PaidAmount, in.ChannelRefNo)
	})
}

// sameCallback 判斷這次回調跟已入帳的內容是否一致（也就是單純重送）。
func sameCallback(o *Order, in ConfirmInput) bool {
	return o.ChannelRefNo != nil &&
		*o.ChannelRefNo == in.ChannelRefNo &&
		o.PaidAmount.Valid &&
		o.PaidAmount.Decimal.Equal(in.PaidAmount)
}

func derefOr(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}
