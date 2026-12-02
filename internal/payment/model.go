package payment

import (
	"time"

	"github.com/shopspring/decimal"
)

// 對齊 DECIMAL(20,4)；payment 不 import wallet，所以自己定義一份
const amountScale = 4

type Status string

const (
	StatusEnabled  Status = "enabled"
	StatusDisabled Status = "disabled"
)

type Direction string

const (
	DirectDeposit  Direction = "deposit"
	DirectWithdraw Direction = "withdraw"
)

type Provider struct {
	ID          int64 `gorm:"primaryKey"`
	Code        string
	Name        string
	Status      Status
	APIBaseURL  string
	CallbackIPs string
	Remark      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Provider) TableName() string {
	return "payment_providers"
}

type Merchant struct {
	ID             int64 `gorm:"primaryKey"`
	ProviderID     int64
	MerchantNo     string
	Name           string
	Status         Status
	CredentialsEnc string
	KeyVersion     int
	Remark         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Merchant) TableName() string {
	return "payment_merchants"
}

type Channel struct {
	ID                  int64 `gorm:"primaryKey"`
	MerchantID          int64
	ProviderID          int64
	ProviderCode        string `gorm:"->"` // 只讀不寫，來自 JOIN p.code
	Direction           Direction
	PayMethod           string
	ProviderChannelCode string
	Name                string
	Status              Status
	Currency            string
	FeeRate             decimal.Decimal     `gorm:"type:decimal(8,6)"`
	FeeFixed            decimal.Decimal     `gorm:"type:decimal(20,4)"`
	MinAmount           decimal.Decimal     `gorm:"type:decimal(20,4)"`
	MaxAmount           decimal.Decimal     `gorm:"type:decimal(20,4)"`
	DailyLimit          decimal.NullDecimal `gorm:"type:decimal(20,4)"`
	Weight              int
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (Channel) TableName() string {
	return "payment_channels"
}

// Fee 是支付商收「我們」的手續費（平台成本），不是扣會員的
func (c *Channel) Fee(amount decimal.Decimal) decimal.Decimal {
	return amount.Mul(c.FeeRate).Add(c.FeeFixed).Round(amountScale)
}

type LogKind string

const (
	LogDepositCreate LogKind = "deposit_create"
	// LogDepositQuery  LogKind = "deposit_query"
	// LogDepositNotify LogKind = "deposit_notify"
	// LogPayoutCreate  LogKind = "payout_create"
	// LogPayoutQuery   LogKind = "payout_query"
	// LogPayoutNotify  LogKind = "payout_notify"
)

type GatewayLog struct {
	ID           int64 `gorm:"primaryKey"`
	ProviderCode string
	MerchantID   int64
	Kind         LogKind
	OrderNo      string
	URL          string
	RequestBody  string
	ResponseBody string
	HTTPStatus   int
	DurationMs   int64
	ClientIP     string
	Error        string
	CreatedAt    time.Time
}

func (GatewayLog) TableName() string {
	return "payment_gateway_logs"
}
