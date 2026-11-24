package wallet

import (
	"fmt"

	"github.com/shopspring/decimal"
)

type BizType string

const (
	BizDeposit        BizType = "deposit"
	BizWithdrawFreeze BizType = "withdraw_freeze"
	BizWithdrawSettle BizType = "withdraw_settle"
	BizWithdrawReject BizType = "withdraw_reject"
	BizManualAdjust   BizType = "manual_adjust"
)

const (
	AmountScale = 4  // 對齊 DECIMAL(20,4)
	maxBizIDLen = 32 // 對齊 biz_id VARCHAR(32)
)

// Change 是一次錢包異動。正 = 入，負 = 出。
// 例：提現凍結 100 → BalanceChange=-100, FrozenChange=+100
type Change struct {
	MemberID      int64
	Currency      string
	BalanceChange decimal.Decimal
	FrozenChange  decimal.Decimal
	BizType       BizType
	BizID         string
	Remark        string
}

func (c Change) validate() error {
	switch {
	case c.MemberID <= 0:
		return fmt.Errorf("%w: member_id required", ErrInvalidChange)
	case c.Currency == "":
		return fmt.Errorf("%w: currency required", ErrInvalidChange)
	case c.BizType == "" || c.BizID == "":
		return fmt.Errorf("%w: biz_type and biz_id required", ErrInvalidChange)
	case len(c.BizID) > maxBizIDLen:
		return fmt.Errorf("%w: biz_id too long", ErrInvalidChange)
	case c.BalanceChange.IsZero() && c.FrozenChange.IsZero():
		return fmt.Errorf("%w: no-op change", ErrInvalidChange)
	case !validScale(c.BalanceChange) || !validScale(c.FrozenChange):
		// 不擋的話 MySQL 會默默四捨五入，帳就差了 0.00005
		return fmt.Errorf("%w: more than %d decimal places", ErrInvalidChange, AmountScale)
	}
	return nil
}

// validScale 回報 d 的小數位數是否不超過 AmountScale。
// 不分正負，Change 內部的檢查用它。
func validScale(d decimal.Decimal) bool {
	return d.Equal(d.Truncate(AmountScale))
}

// ValidAmount 給單據金額用（充值、提現…）：必須 > 0，且小數位數不超過 AmountScale。
func ValidAmount(d decimal.Decimal) bool {
	return d.IsPositive() && validScale(d)
}
