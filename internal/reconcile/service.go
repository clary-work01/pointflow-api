package reconcile

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

type Service struct {
	db   *gorm.DB
	repo *Repo
}

func NewService(db *gorm.DB, repo *Repo) *Service {
	return &Service{db: db, repo: repo}
}

// Run 跑所有檢查，回傳所有對不上的地方。
// error 只代表「對帳程式本身壞了」（例如 DB 斷線），對不上不算 error
func (s *Service) Run(ctx context.Context) ([]MisMatch, error) {
	var misMatches []MisMatch

	rows, err := s.repo.walletVsLedger(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}

	for _, r := range rows {
		misMatches = append(misMatches, MisMatch{
			Check: "wallet_vs_ledger",
			Ref:   fmt.Sprintf("wallet:%d", r.WalletID),
			Detail: fmt.Sprintf("balance=%s ledger=%s, frozen=%s ledger=%s",
				r.Balance, r.SumBalance, r.Frozen, r.SumFrozen),
		})
	}

	return misMatches, nil
}
