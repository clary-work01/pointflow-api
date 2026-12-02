package payment

import (
	"context"

	"github.com/shopspring/decimal"
)

// Adapter 是每家支付商都要有的部分。
// 充值、代付拆成兩個介面：不是每家都有代付，不支援的就不用寫空方法。
type Adapter interface {
	Code() string
	NotifyAck() Ack
}

type DepositAdapter interface {
	Adapter
	CreateDeposit(ctx context.Context, cfg *GatewayConfig, req *DepositRequest) (*DepositResult, error)
}

type Ack struct {
	ContentType string
	Body        []byte
}

// GatewayConfig 是呼叫支付商 API 需要的全部設定（已解密）。
// 由 Service 從 Provider + Merchant 組出來，只活在一次請求裡。
// adapter 只拿得到這個，碰不到 DB，也不知道 cipher 的存在。
type GatewayConfig struct {
	ProviderCode     string
	APIBaseURL       string
	MerchantID       int64
	MerchantNo       string
	DepositNotifyURL string
	PayoutNotifyURL  string
	Credentials      []byte // 解密後的 JSON，各 adapter 自己 unmarshal 成自己的 struct
}

type DepositRequest struct {
	OrderNo     string
	MemberID    int64
	Amount      decimal.Decimal
	Currency    string
	ChannelCode string // = payment_channels.provider_channel_code，由 Service 填
	ClientIP    string // 很多家風控會要會員的 IP
}

type DepositResult struct {
	ProviderOrderNo string
	PayURL          string
}
