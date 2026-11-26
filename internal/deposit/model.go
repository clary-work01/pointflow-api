package deposit

import (
	"time"

	"github.com/shopspring/decimal"
)

type Status string

const (
	StatusPending Status = "pending"
	StatusSuccess Status = "success"
	StatusFailed  Status = "failed"
)

type Order struct {
	ID           int64 `gorm:"primaryKey"`
	OrderNo      string
	MemberID     int64
	Status       Status
	Currency     string
	Amount       decimal.Decimal     `gorm:"type:decimal(20,4)"` // 申請金額
	PaidAmount   decimal.NullDecimal `gorm:"type:decimal(20,4)"` // 可為 NULL
	ChannelRefNo *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (Order) TableName() string { return "deposit_orders" }

type CreateInput struct {
	MemberID int64
	Currency string
	Amount   decimal.Decimal
}

type ConfirmInput struct {
	OrderNo      string
	PaidAmount   decimal.Decimal
	ChannelRefNo string
}
