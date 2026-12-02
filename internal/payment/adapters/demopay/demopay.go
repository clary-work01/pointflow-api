package demopay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/clary-work01/pointflow-api/internal/payment"
	"github.com/shopspring/decimal"
)

const Code = "demopay"

// 編譯期檢查有沒有實作完整
// 少實作一個方法就直接編不過，不會等到執行時才回 ErrNotSupported
var (
	_ payment.DepositAdapter = (*Adapter)(nil)
	// _ payment.PayoutAdapter  = (*Adapter)(nil)
)

type credentials struct {
	Key string `json:"key"` // MD5 簽名 key
}

type Adapter struct {
	client *http.Client
}

func New(client *http.Client) *Adapter {
	return &Adapter{client: client}
}

func (a *Adapter) Code() string {
	return Code
}

func (a *Adapter) NotifyAck() payment.Ack {
	return payment.Ack{
		ContentType: "text/plain; charset=utf-8",
		Body:        []byte("success"),
	}
}

// ---------- deposit ----------

func (a *Adapter) CreateDeposit(ctx context.Context, cfg *payment.GatewayConfig, req *payment.DepositRequest) (*payment.DepositResult, error) {
	cred, err := parseCred(cfg)
	if err != nil {
		return nil, err
	}
	amt, err := formatAmount(req.Amount)
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"mch_id":       cfg.MerchantNo,
		"out_trade_no": req.OrderNo,
		"amount":       amt,
		"channel":      req.ChannelCode,
		"notify_url":   cfg.DepositNotifyURL,
		"client_ip":    req.ClientIP,
		"timestamp":    strconv.FormatInt(time.Now().Unix(), 10),
	}
	params["sign"] = sign(params, cred.Key)

	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			TradeNo string `json:"trade_no"`
			PayURL  string `json:"pay_url"`
		} `json:"data"`
	}
	if err := a.post(ctx, cfg.APIBaseURL+"/api/pay/create", params, &resp); err != nil {
		return nil, err // 網路 / 5xx / 解析失敗 = 結果未知
	}
	if resp.Code != 0 {
		// 只有對方明確回業務錯誤碼，才是「確定沒建單」
		return nil, fmt.Errorf("%w: code=%d msg=%s", payment.ErrProviderRejected, resp.Code, resp.Msg)
	}
	if resp.Data.PayURL == "" {
		return nil, fmt.Errorf("demopay: code=0 but empty pay_url")
	}
	return &payment.DepositResult{
		ProviderOrderNo: resp.Data.TradeNo,
		PayURL:          resp.Data.PayURL,
	}, nil
}

// ---------- helpers ----------
func parseCred(cfg *payment.GatewayConfig) (*credentials, error) {
	var c credentials
	if err := json.Unmarshal(cfg.Credentials, &c); err != nil {
		return nil, fmt.Errorf("demopay credentials: %w", err)
	}
	if c.Key == "" {
		return nil, fmt.Errorf("demopay credentials: empty key")
	}
	return &c, nil
}

// demopay 只收 2 位小數。我們是 4 位，超出精度要直接拒絕，
// 不能自己四捨五入送出去，不然回調金額會對不上 → amount mismatch
func formatAmount(d decimal.Decimal) (string, error) {
	// 比較原值和四捨五入後的值是否相等
	// 相等就代表 d 本來就不超過兩位小數，四捨五入沒有改變它。不相等就代表有第三位以後的非零小數
	if !d.Equal(d.Round(2)) {
		return "", fmt.Errorf("%w: %s (max 2 decimals)", payment.ErrInvalidAmount, d)
	}
	// StringFixed(2) 固定輸出兩位小數，不足的會補 0
	return d.StringFixed(2), nil
}

func sign(params map[string]string, key string) string {
	return payment.MD5Upper(payment.SortedParams(params, "sign") + "&key=" + key)
}

func (a *Adapter) post(ctx context.Context, endpoint string, params map[string]string, out any) error {
	form := make(url.Values, len(params))
	for k, v := range params {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("demopay new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("demopay request: %w", err)
	}
	defer resp.Body.Close()

	// 5xx 不代表對方沒處理，只能算「未知」
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("demopay http status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("demopay decode response: %w", err)
	}
	return nil
}
