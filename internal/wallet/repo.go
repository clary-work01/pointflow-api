package wallet

import (
	"context"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) lockWallet(ctx context.Context, tx *gorm.DB, memberID int64, currency string) (*Wallet, error) {
	var w Wallet
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("member_id = ? AND currency = ?", memberID, currency).
		Take(&w).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrWalletNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock wallet (member=%d, currency=%s): %w", memberID, currency, err)
	}
	return &w, nil
}

func (r *Repo) insertTxn(ctx context.Context, tx *gorm.DB, t *WalletTxn) error {
	err := tx.WithContext(ctx).Create(t).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateBiz
	}

	if err != nil {
		return fmt.Errorf("insert wallet txn (biz=%s/%s): %w", t.BizType, t.BizID, err)
	}
	return nil
}

func (r *Repo) updateBalances(ctx context.Context, tx *gorm.DB, walletID int64, balance, frozen decimal.Decimal) error {
	res := tx.WithContext(ctx).
		Model(&Wallet{}).
		Where("id = ?", walletID).
		Updates(map[string]any{"balance": balance, "frozen": frozen})

	if res.Error != nil {
		return fmt.Errorf("update wallet %d: %w", walletID, res.Error)
	}
	return nil
}

// exists 只確認錢包存在，不加鎖、只撈 id
func (r *Repo) exists(ctx context.Context, memberID int64, currency string) error {
	var w Wallet
	err := r.db.WithContext(ctx).
		Select("id").
		Where("member_id = ? AND currency = ?", memberID, currency).
		Take(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrWalletNotFound
	}
	if err != nil {
		return fmt.Errorf("check wallet (member=%d, currency=%s): %w", memberID, currency, err)
	}
	return nil
}
