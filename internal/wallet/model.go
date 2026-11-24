package wallet

import (
	"time"

	"github.com/shopspring/decimal"
)

type Wallet struct {
	ID        int64 `gorm:"primaryKey"`
	MemberID  int64
	Currency  string
	Balance   decimal.Decimal `gorm:"type:decimal(20,4)"`
	Frozen    decimal.Decimal `gorm:"type:decimal(20,4)"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type WalletTxn struct {
	ID            int64 `gorm:"primaryKey"`
	WalletID      int64
	MemberID      int64
	BizType       string
	BizID         string
	BalanceChange decimal.Decimal `gorm:"type:decimal(20,4)"`
	BalanceAfter  decimal.Decimal `gorm:"type:decimal(20,4)"`
	FrozenChange  decimal.Decimal `gorm:"type:decimal(20,4)"`
	FrozenAfter   decimal.Decimal `gorm:"type:decimal(20,4)"`
	Remark        string
	CreatedAt     time.Time
}

func (Wallet) TableName() string    { return "wallets" }
func (WalletTxn) TableName() string { return "wallet_txns" }
