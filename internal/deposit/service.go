package deposit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const maxOrderNoAttempts = 3

type Service struct {
	db     *gorm.DB // 只用來開交易、或傳給 repo 做非交易的讀取
	repo   *Repo
	wallet *wallet.Service
	member *member.Service
}

func NewService(db *gorm.DB, repo *Repo, w *wallet.Service, m *member.Service) *Service {
	return &Service{db: db, repo: repo, wallet: w, member: m}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Order, error) {
	// 跟錢包用同一套規則：> 0 且最多 4 位小數，不然 DB 會默默四捨五入
	if !wallet.ValidAmount(in.Amount) {
		return nil, ErrInvalidAmount
	}

	if err := s.member.EnsureActive(ctx, in.MemberID); err != nil {
		return nil, fmt.Errorf("check member: %w", err)
	}

	// 在 deposit 這層把 ErrWalletNotFound 轉成自己的語意：
	// 建單時找不到錢包 = 使用者選了不支援的幣別（4xx）
	// 回調時找不到錢包 = 資料出問題（5xx），兩者不能共用同一個對應
	if err := s.wallet.EnsureExists(ctx, in.MemberID, in.Currency); err != nil {
		if errors.Is(err, wallet.ErrWalletNotFound) {
			return nil, ErrCurrencyNotSupported
		}
		return nil, fmt.Errorf("check wallet: %w", err)
	}

	// 撞號處理：UNIQUE 鍵加上重試
	// 連續撞號 3 次幾乎不可能發生， 真的發生的話，多半是隨機數或 encoding 寫錯了，所以要當成非預期錯誤，回 500 並 log ERROR，不要繼續重試
	for range maxOrderNoAttempts {
		// 每次重試都用新的 struct，避免上一輪失敗留下的欄位（ID、時間）被帶進來
		o := &Order{
			OrderNo:  newOrderNo(time.Now()),
			MemberID: in.MemberID,
			Currency: in.Currency,
			Amount:   in.Amount,
			Status:   StatusPending,
		}
		err := s.repo.insert(s.db.WithContext(ctx), o)
		if errors.Is(err, ErrDuplicateOrderNo) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return o, nil
	}
	return nil, fmt.Errorf("create deposit order: %d attempts: %w", maxOrderNoAttempts, ErrDuplicateOrderNo)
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
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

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

		if !in.PaidAmount.Equal(o.Amount) { // 一定要用 Equal，不能用 ==
			return ErrAmountMismatch // 目前的規則：金額不符就拒絕，之後可以改成轉人工審核
		}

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
