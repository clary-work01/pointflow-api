package withdraw

import (
	"time"

	"github.com/shopspring/decimal"
)

type Status string

const (
	StatusPendingReview Status = "pending_review" // 已凍結，等風控審核
	StatusApproved      Status = "approved"       // 審核通過，等財務鎖單
	StatusProcessing    Status = "processing"     // 財務已鎖單，轉帳中
	StatusPaid          Status = "paid"           // 終態：已出款
	StatusRejected      Status = "rejected"       // 終態：拒絕 / 出款失敗，已解凍
	StatusCancelled     Status = "cancelled"      // 終態：會員取消，已解凍
)

// inflightStatuses 是「錢還凍結著」的狀態。
// 對帳不變式：某錢包的 frozen = 這些狀態的單 amount 總和
var InflightStatuses = []Status{StatusPendingReview, StatusApproved, StatusProcessing}

const PayoutChannelManual = "manual"

type Order struct {
	ID       int64 `gorm:"primaryKey"`
	OrderNo  string
	MemberID int64

	Currency     string
	Amount       decimal.Decimal `gorm:"type:decimal(20,4)"`
	Fee          decimal.Decimal `gorm:"type:decimal(20,4)"`
	ActualAmount decimal.Decimal `gorm:"type:decimal(20,4)"`

	Status Status

	BankName    string
	AccountName string
	AccountNo   string

	PayoutChannel string
	PayoutRefNo   *string

	// 建單時還沒有值的欄位都用指標：零值會被寫成 0 / '0000-00-00'，NULL 才是「還沒發生」
	ReviewerID   *int64
	ReviewedAt   *time.Time
	OperatorID   *int64
	LockedAt     *time.Time
	PaidAt       *time.Time
	RejectedBy   *int64
	RejectReason *string
	ClosedAt     *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Order) TableName() string { return "withdraw_orders" }

func (o *Order) ensureOperator(adminID int64) error {
	if o.OperatorID == nil || *o.OperatorID != adminID {
		return ErrNotOperator
	}
	return nil
}

// ---- inputs ----

type CreateInput struct {
	MemberID    int64
	Currency    string
	Amount      decimal.Decimal
	BankName    string
	AccountName string
	AccountNo   string
}

type AdminAction struct {
	AdminID int64
	OrderNo string
}

type PaidInput struct {
	AdminID     int64
	OrderNo     string
	PayoutRefNo string
}

type RejectInput struct {
	AdminID int64
	OrderNo string
	Reason  string
}
