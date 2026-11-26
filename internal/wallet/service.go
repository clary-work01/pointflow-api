package wallet

import (
	"context"

	"gorm.io/gorm"
)

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) Apply(ctx context.Context, tx *gorm.DB, c Change) (*WalletTxn, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}

	// 1. 鎖錢包：同一個錢包的異動從這裡開始排隊
	w, err := s.repo.lockWallet(ctx, tx, c.MemberID, c.Currency)
	if err != nil {
		return nil, err
	}

	balanceAfter := w.Balance.Add(c.BalanceChange)
	frozenAfter := w.Frozen.Add(c.FrozenChange)

	// 2. 先寫帳變：讓「重複」優先於「餘額不足」被判斷出來
	t := &WalletTxn{
		WalletID:      w.ID,
		MemberID:      c.MemberID,
		BizType:       string(c.BizType),
		BizID:         c.BizID,
		BalanceChange: c.BalanceChange,
		BalanceAfter:  balanceAfter,
		FrozenChange:  c.FrozenChange,
		FrozenAfter:   frozenAfter,
		Remark:        c.Remark,
	}
	if err := s.repo.insertTxn(ctx, tx, t); err != nil {
		return nil, err
	}

	// 3. 業務檢查：失敗時呼叫方 rollback，剛剛寫的帳變也會一起撤銷
	if balanceAfter.IsNegative() {
		return nil, ErrInsuffientBalance
	}
	if frozenAfter.IsNegative() {
		return nil, ErrInsuffientFrozen
	}

	// 4. 更新餘額（DB 的 CHECK constraint 是最後一道保險）
	if err := s.repo.updateBalances(ctx, tx, t.WalletID, balanceAfter, frozenAfter); err != nil {
		return nil, err
	}
	return t, nil
}

// EnsureExists 給其他 feature 建單前檢查用（非交易、不加鎖）
func (s *Service) EnsureExists(ctx context.Context, memberID int64, currency string) error {
	return s.repo.exists(ctx, memberID, currency)
}
