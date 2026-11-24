package wallet

import (
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestChange_Validate(t *testing.T) {
	valid := Change{MemberID: 1, Currency: "TWD", BalanceChange: decimal.NewFromInt(10), BizType: BizDeposit, BizID: "D001"}

	tests := []struct {
		name    string
		mutate  func(*Change)
		wantErr bool
	}{
		{"valid", func(*Change) {}, false},
		{"no member", func(c *Change) { c.MemberID = 0 }, true},
		{"no currency", func(c *Change) { c.Currency = "" }, true},
		{"no biz id", func(c *Change) { c.BizID = "" }, true},
		{"biz id too long", func(c *Change) { c.BizID = strings.Repeat("x", 33) }, true},
		{"no-op", func(c *Change) { c.BalanceChange = decimal.Zero }, true},
		{"5 decimals", func(c *Change) { c.BalanceChange = decimal.RequireFromString("0.00001") }, true},
		{"4 decimals ok", func(c *Change) { c.BalanceChange = decimal.RequireFromString("0.0001") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := valid
			tt.mutate(&c)
			err := c.validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidChange) {
				t.Errorf("err = %v, want wrapping ErrInvalidChange", err)
			}
		})
	}
}
