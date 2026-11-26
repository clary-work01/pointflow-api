package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/clary-work01/pointflow-api/internal/infra/db"
	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/platform/config"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const currency = "TWD"

var devMembers = []struct {
	username string
	balance  string
}{
	{"dev_alice", "1000"},
	{"dev_bob", "0"},
}

func main() {
	if err := run(); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.IsProduction() {
		return errors.New("refuse to seed in production")
	}

	ctx := context.Background()
	gormDB, err := db.NewMySQL(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect mysql: %w", err)
	}
	ws := wallet.NewService(wallet.NewRepo(gormDB))

	for _, m := range devMembers {
		if err := seedMemberAndWallet(ctx, gormDB, ws, m.username, decimal.RequireFromString(m.balance)); err != nil {
			return fmt.Errorf("seed %s: %w", m.username, err)
		}
	}
	return nil
}

func seedMemberAndWallet(ctx context.Context, gormDB *gorm.DB, ws *wallet.Service, username string, balance decimal.Decimal) error {
	return gormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		m := member.Member{Username: username, Status: member.StatusActive}
		if err := tx.Where("username = ?", username).FirstOrCreate(&m).Error; err != nil {
			return fmt.Errorf("member: %w", err)
		}

		// 不帶 Balance：錢包一律從 0 開始
		// 原則是：錢包餘額只能透過 wallet.Apply 改變，seed 也一樣
		w := wallet.Wallet{MemberID: m.ID, Currency: currency}
		if err := tx.Where("member_id = ? AND currency = ?", m.ID, currency).FirstOrCreate(&w).Error; err != nil {
			return fmt.Errorf("wallet: %w", err)
		}

		if balance.IsPositive() {
			_, err := ws.Apply(ctx, tx, wallet.Change{
				MemberID:      m.ID,
				Currency:      currency,
				BalanceChange: balance,
				FrozenChange:  decimal.Zero,
				BizType:       wallet.BizManualAdjust,
				BizID:         fmt.Sprintf("seed-%d", m.ID), // 不用 username：username 最長 32，加前綴會超過 biz_id 長度
				Remark:        "dev seed initial balance",
			})
			// 重跑 seed 會撞 uk_biz，代表已經發過了，視為成功
			if err != nil && !errors.Is(err, wallet.ErrDuplicateBiz) {
				return fmt.Errorf("initial balance: %w", err)
			}
		}

		// 印出 member_id，打 API 時 X-Member-ID 就填這個
		slog.Info("seeded", "username", username, "member_id", m.ID, "currency", currency)
		return nil
	})
}
