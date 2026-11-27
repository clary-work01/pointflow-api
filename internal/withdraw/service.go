package withdraw

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	maxOrderNoAttempts = 3
	maxPayeeFieldLen   = 64 // 對齊 bank_name / account_name / account_no VARCHAR(64)
)

type Service struct {
	db     *gorm.DB // 只用來開交易、或傳給 repo 做非交易的讀取
	repo   *Repo
	member *member.Service
	wallet *wallet.Service
}

func NewService(db *gorm.DB, repo *Repo, m *member.Service, w *wallet.Service) *Service {
	return &Service{db: db, repo: repo, member: m, wallet: w}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Order, error) {
	// 1. 驗證金額、收款資訊
	if !wallet.ValidAmount(in.Amount) {
		return nil, ErrInvalidAmount
	}
	if err := in.validatePayee(); err != nil {
		return nil, err
	}

	// 2. 會員是否 active
	if err := s.member.EnsureActive(ctx, in.MemberID); err != nil {
		return nil, fmt.Errorf("check member: %w", err)
	}

	// 3. 錢包是否存在
	if err := s.wallet.EnsureExists(ctx, in.MemberID, in.Currency); err != nil {
		if errors.Is(err, wallet.ErrWalletNotFound) {
			return nil, ErrCurrencyNotSupported
		}
		return nil, fmt.Errorf("check wallet: %w", err)
	}

	// 4. 開交易建單 + 凍結；撞號就「整個交易」重來
	//    每輪都是新的交易、新的 struct，上一輪留下的東西都跟著 rollback 了
	for range maxOrderNoAttempts {
		o, err := s.createTx(ctx, in)
		if errors.Is(err, ErrDuplicateOrderNo) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return o, nil
	}

	return nil, fmt.Errorf("create withdraw order: %d attempts: %w", maxOrderNoAttempts, ErrDuplicateOrderNo)
}

func (s *Service) createTx(ctx context.Context, in CreateInput) (*Order, error) {
	o := &Order{
		OrderNo:  newOrderNo(time.Now()),
		MemberID: in.MemberID,

		Currency:     in.Currency,
		Amount:       in.Amount,
		ActualAmount: in.Amount,
		Fee:          decimal.Zero, // 手續費之後再做，先固定 0

		Status: StatusPendingReview,

		BankName:    strings.TrimSpace(in.BankName),
		AccountName: strings.TrimSpace(in.AccountName),
		AccountNo:   strings.TrimSpace(in.AccountNo),

		PayoutChannel: PayoutChannelManual,
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// a. 凍結：bal -X, frz +X
		//    Apply 第一步會 FOR UPDATE 鎖錢包，所以同一個錢包的建單會在這裡排隊。
		//    餘額不足 → Apply 回錯 → 整個交易 rollback，不會留下沒凍結的孤兒單
		if _, err := s.wallet.Apply(ctx, tx, wallet.Change{
			MemberID:      o.MemberID,
			Currency:      o.Currency,
			BalanceChange: o.Amount.Neg(),
			FrozenChange:  o.Amount,
			BizType:       wallet.BizWithdrawFreeze,
			BizID:         o.OrderNo,
		}); err != nil {
			// biz_id 就是 order_no：撞到 uk_biz 等於撞號
			if errors.Is(err, wallet.ErrDuplicateBiz) {
				return ErrDuplicateOrderNo
			}
			return fmt.Errorf("freeze wallet: %w", err)
		}

		// b. 拿著錢包鎖才檢查「進行中的單」，兩個併發建單才不會都檢查通過
		inflight, err := s.repo.hasInflight(tx, o.MemberID, o.Currency)
		if err != nil {
			return err
		}
		if inflight {
			return ErrWithdrawInProgress
		}

		// c. 建單
		return s.repo.insert(tx, o)
	})

	if err != nil {
		return nil, err
	}
	return o, nil
}

// Approve 風控審核通過：只改狀態，錢包不動
func (s *Service) Approve(ctx context.Context, in AdminAction) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		if o.Status != StatusPendingReview {
			return ErrInvalidStatus
		}

		return s.repo.transitStatus(tx, o.ID, o.Status, StatusApproved, map[string]any{
			"reviewer_id": in.AdminID,
			"reviewed_at": time.Now(),
		})
	})
}

// Lock 財務鎖單：防止兩個財務同時對同一張單轉帳
func (s *Service) Lock(ctx context.Context, in AdminAction) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		if o.Status != StatusApproved {
			return ErrInvalidStatus
		}

		return s.repo.transitStatus(tx, o.ID, o.Status, StatusProcessing, map[string]any{
			"operator_id": in.AdminID,
			"locked_at":   time.Now(),
		})
	})
}

// Unlock 釋放鎖單：只有鎖單的人能放，放回 approved 讓別人接手
func (s *Service) Unlock(ctx context.Context, in AdminAction) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		if o.Status != StatusProcessing {
			return ErrInvalidStatus
		}

		if o.OperatorID == nil || *o.OperatorID != in.AdminID {
			return ErrNotOperator
		}

		return s.repo.transitStatus(tx, o.ID, o.Status, StatusApproved, map[string]any{
			"operator_id": nil,
			"locked_at":   nil,
		})
	})
}

// MarkPaid 財務轉帳完成後確認出款：frz -X（錢真正離開平台）
// paid 是終態，出錯只能用 manual_adjust 另外調帳，不能回頭改單
func (s *Service) MarkPaid(ctx context.Context, in PaidInput) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		if o.Status != StatusProcessing {
			return ErrInvalidStatus
		}
		if o.OperatorID == nil || *o.OperatorID != in.AdminID {
			return ErrNotOperator
		}

		if _, err := s.wallet.Apply(ctx, tx, wallet.Change{
			MemberID:      o.MemberID,
			Currency:      o.Currency,
			BalanceChange: decimal.Zero,
			FrozenChange:  o.Amount.Neg(),
			BizType:       wallet.BizWithdrawSettle,
			BizID:         o.OrderNo,
		}); err != nil {
			// ErrInsuffientFrozen 在這裡 = 凍結金額跟單據對不上，是資料問題，讓它走 500 告警
			return fmt.Errorf("settle wallet: %w", err)
		}
		return s.repo.transitStatus(tx, o.ID, o.Status, StatusPaid, map[string]any{
			"paid_at":       time.Now(),
			"payout_ref_no": in.PayoutRefNo,
		})
	})
}

// Cancel 會員取消：只限還沒審核的單。審核通過之後就只能由後台退回。
func (s *Service) Cancel(ctx context.Context, memberID int64, orderNo string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, orderNo)
		if err != nil {
			return err
		}

		if o.MemberID != memberID {
			return ErrOrderNotFound
		}
		if o.Status != StatusPendingReview {
			return ErrInvalidStatus
		}

		if err := s.unfreeze(ctx, tx, o, "member cancel"); err != nil {
			return err
		}

		return s.repo.transitStatus(tx, o.ID, o.Status, StatusCancelled, map[string]any{
			"closed_at": time.Now(),
		})
	})
}

// Reject 拒絕 / 出款失敗：解凍退回 bal +X, frz -X
func (s *Service) Reject(ctx context.Context, in RejectInput) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := s.repo.lockByOrderNo(tx, in.OrderNo)
		if err != nil {
			return err
		}

		switch o.Status {
		case StatusPendingReview, StatusApproved:
		case StatusProcessing:
			if o.OperatorID == nil || *o.OperatorID != in.AdminID {
				return ErrNotOperator
			}
		default:
			return ErrInvalidStatus
		}

		if err := s.unfreeze(ctx, tx, o, "admin reject"); err != nil {
			return err
		}

		return s.repo.transitStatus(tx, o.ID, o.Status, StatusRejected, map[string]any{
			"rejected_by":   in.AdminID,
			"reject_reason": in.Reason,
			"closed_at":     time.Now(),
		})
	})
}

// unfreeze 解凍退回：bal +X, frz -X
// 會員取消和後台拒絕共用 withdraw_reject：同一張單兩者只會發生一個，用 remark 區分
func (s *Service) unfreeze(ctx context.Context, tx *gorm.DB, o *Order, remark string) error {
	if _, err := s.wallet.Apply(ctx, tx, wallet.Change{
		MemberID:      o.MemberID,
		Currency:      o.Currency,
		BalanceChange: o.Amount,
		FrozenChange:  o.Amount.Neg(),
		BizType:       wallet.BizWithdrawReject,
		BizID:         o.OrderNo,
		Remark:        remark,
	}); err != nil {
		return fmt.Errorf("unfreeze wallet: %w", err)
	}

	return nil
}

func (in CreateInput) validatePayee() error {
	for name, v := range map[string]string{
		"bank_name":    in.BankName,
		"account_name": in.AccountName,
		"account_no":   in.AccountNo,
	} {
		v = strings.TrimSpace(v)
		// VARCHAR(64) 算的是字元數不是 byte，中文戶名要用 RuneCount
		if v == "" || utf8.RuneCountInString(v) > maxPayeeFieldLen {
			return fmt.Errorf("%w: %s", ErrInvalidPayee, name)
		}
	}
	return nil
}
