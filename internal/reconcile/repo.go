package reconcile

import (
	"fmt"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repo struct {
}

func NewRepo() *Repo {
	return &Repo{}
}

type walletSumRow struct {
	WalletID   int64
	Balance    decimal.Decimal `gorm:"type:decimal(20,4)"`
	Frozen     decimal.Decimal `gorm:"type:decimal(20,4)"`
	SumBalance decimal.Decimal `gorm:"type:decimal(20,4)"`
	SumFrozen  decimal.Decimal `gorm:"type:decimal(20,4)"`
}

func (r *Repo) walletVsLedger(db *gorm.DB) ([]walletSumRow, error) {
	var rows []walletSumRow

	err := db.Raw(`
		SELECT w.id AS wallet_id,
			w.balance, 
			w.frozen,
			COALESCE(SUM(t.balance_change),0) AS sum_balance, 
			COALESCE(SUM(t.frozen_change),0) AS sum_frozen
		FROM wallets w
		LEFT JOIN wallet_txns t ON t.wallet_id = w.id
		GROUP BY w.id
		HAVING w.balance != sum_balance OR w.frozen != sum_frozen
	`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("wallet vs ledger: %w", err)
	}
	return rows, nil
}
