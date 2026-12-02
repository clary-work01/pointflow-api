package payment

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	db           *gorm.DB
	repo         *Repo
	adapters     *AdapterRegistry
	cipher       *Cipher
	callbackBase string
}

func NewService(db *gorm.DB, repo *Repo, adapters *AdapterRegistry, c *Cipher, callbackBase string) *Service {
	return &Service{
		db:           db,
		repo:         repo,
		adapters:     adapters,
		cipher:       c,
		callbackBase: strings.TrimRight(callbackBase, "/"),
	}
}

// 照條件篩出可用通道，再按權重隨機挑一個。
// 這是熱路徑，量大以後通道清單要做 local cache（TTL 幾秒），後台改通道時主動清掉。
func (s *Service) SelectDepositChannel(ctx context.Context, currency, payMethod string, amount decimal.Decimal) (*Channel, error) {
	chs, err := s.repo.findCandidates(s.db.WithContext(ctx),
		DirectDeposit,
		currency,
		payMethod,
		amount,
	)
	if err != nil {
		return nil, err
	}
	// TODO: 過濾 daily_limit 已滿的（Redis 計數，Confirm 成功時累加）
	ch := pickWeighted(chs)
	if ch == nil {
		return nil, ErrNoAvailableChannel
	}
	return ch, nil
}

// ---------- 充值下單 ----------
func (s *Service) CreateDeposit(ctx context.Context, ch *Channel, req DepositRequest) (*DepositResult, error) {
	acct, prov, err := s.loadGatewayConfig(ctx, ch.MerchantID)
	if err != nil {
		return nil, err
	}
	ad, err := s.adapters.depositAdapter(prov.Code)
	if err != nil {
		return nil, err
	}
	req.ChannelCode = ch.ProviderChannelCode

	tctx, tr := withTrace(ctx)
	res, err := ad.CreateDeposit(tctx, acct, &req)
	s.saveLog(ctx, newLog(prov.Code, acct.MerchantID, LogDepositCreate, req.OrderNo, tr, "", err))
	if err != nil {
		return nil, fmt.Errorf("%s create deposit: %w", prov.Code, err)
	}
	return res, nil
}

// ---------- internal ----------

func pickWeighted(chs []*Channel) *Channel {
	total := 0
	for _, c := range chs {
		total += c.Weight
	}
	if total <= 0 {
		return nil
	}
	n := rand.IntN(total)
	for i := range chs {
		if n < chs[i].Weight {
			return chs[i]
		}
		n -= chs[i].Weight
	}
	return nil
}

// CreatePayout / QueryPayout / QueryBalance 跟上面同一個模式：
// loadGatewayConfig → reg.payout → withTrace → saveLog
func (s *Service) loadGatewayConfig(ctx context.Context, merchantID int64) (*GatewayConfig, *Provider, error) {
	db := s.db.WithContext(ctx)
	m, err := s.repo.findMerchant(db, merchantID)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.repo.findProvider(db, m.ProviderID)
	if err != nil {
		return nil, nil, err
	}
	cred, err := s.cipher.Decrypt(m.CredentialsEnc, m.KeyVersion, credAAD(m.ProviderID, m.MerchantNo))
	if err != nil {
		return nil, nil, fmt.Errorf("merchant %d credentials: %w", m.ID, err)
	}
	return &GatewayConfig{
		ProviderCode:     p.Code,
		APIBaseURL:       p.APIBaseURL,
		MerchantID:       m.ID,
		MerchantNo:       m.MerchantNo,
		DepositNotifyURL: fmt.Sprintf("%s/callback/%s/%d/deposit", s.callbackBase, p.Code, m.ID),
		PayoutNotifyURL:  fmt.Sprintf("%s/callback/%s/%d/payout", s.callbackBase, p.Code, m.ID),
		Credentials:      cred,
	}, p, nil
}

// saveLog 是 best-effort：寫失敗不能影響金流主流程，也不往上傳，
// 所以這裡就是這個錯誤的邊界，在這裡 log 一次。
// 用 WithoutCancel：request 被取消時，log 還是要寫進去。
func (s *Service) saveLog(ctx context.Context, l *GatewayLog) {
	ctx = context.WithoutCancel(ctx)
	if err := s.repo.insertLog(s.db.WithContext(ctx), l); err != nil {
		slog.WarnContext(ctx, "save payment gateway log failed",
			"err", err,
			"kind", l.Kind,
			"order_no", l.OrderNo,
		)
	}
}

func newLog(code string, merchantID int64, kind LogKind, orderNo string, tr *Trace, ip string, err error) *GatewayLog {
	l := &GatewayLog{
		ProviderCode: code,
		MerchantID:   merchantID,
		Kind:         kind,
		OrderNo:      orderNo,
		URL:          tr.URL,
		RequestBody:  string(tr.ReqBody),
		ResponseBody: string(tr.RespBody),
		HTTPStatus:   tr.HTTPStatus,
		DurationMs:   tr.Duration.Milliseconds(),
		ClientIP:     ip,
	}
	if err != nil {
		msg := err.Error()
		l.Error = msg[:min(len(msg), 512)]
	}
	return l
}
