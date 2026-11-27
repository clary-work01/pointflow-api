package wallet_test

import (
	"context"
	"errors"
	"testing"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/platform/dbtest"
	"github.com/clary-work01/pointflow-api/internal/platform/testx"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"gorm.io/gorm"
)

const currency = "TWD"

type fixture struct {
	db       *gorm.DB
	svc      *wallet.Service
	memberID int64
	walletID int64
}

func setupFixture(t *testing.T, balance, frozen string) fixture {
	t.Helper()
	db := dbtest.DB(t)

	m := member.Member{Username: testx.Uniq(), Status: member.StatusActive}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}

	w := wallet.Wallet{
		MemberID: m.ID,
		Currency: currency,
		Balance:  testx.Dec(balance),
		Frozen:   testx.Dec(frozen),
	}
	if err := db.Create(&w).Error; err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	return fixture{
		db:       db,
		svc:      wallet.NewService(wallet.NewRepo(db)),
		memberID: m.ID,
		walletID: w.ID,
	}
}

// 模擬之後的 usecase：開交易 → Apply → 回傳 error 就 rollback
func (f *fixture) apply(bizType wallet.BizType, bizID, balChange, frzChange string) (*wallet.WalletTxn, error) {
	var out *wallet.WalletTxn
	err := f.db.Transaction(func(tx *gorm.DB) error {
		txn, err := f.svc.Apply(context.Background(), tx, wallet.Change{
			MemberID:      f.memberID,
			Currency:      currency,
			BalanceChange: testx.Dec(balChange),
			FrozenChange:  testx.Dec(frzChange),
			BizType:       bizType,
			BizID:         bizID,
		})
		out = txn
		return err
	})
	return out, err
}

func (f *fixture) loadTnxs(t *testing.T) []wallet.WalletTxn {
	t.Helper()
	var txns []wallet.WalletTxn
	if err := f.db.Where("wallet_id = ?", f.walletID).
		Order("id").
		Find(&txns).Error; err != nil {
		t.Fatalf("load txns: %v", err)
	}
	return txns
}

func (f *fixture) assertWallet(t *testing.T, wantBal, wantFrz string) {
	t.Helper()
	var w wallet.Wallet
	if err := f.db.First(&w, f.walletID).Error; err != nil {
		t.Fatalf("load wallet: %v", err)
	}
	if !w.Balance.Equal(testx.Dec(wantBal)) || !w.Frozen.Equal(testx.Dec(wantFrz)) {
		t.Errorf("wallet = (%s, %s), want (%s, %s)", w.Balance, w.Frozen, wantBal, wantFrz)
	}
}

// 按錯誤種類計數（nil = 成功），遇到沒預期到的錯誤直接 fail
func tally(t *testing.T, errs []error, knownErr ...error) map[error]int {
	t.Helper()
	got := map[error]int{}

next:
	for _, err := range errs {
		if err == nil {
			got[nil]++
			continue
		}

		for _, k := range knownErr {
			if errors.Is(err, k) {
				got[k]++
				continue next
			}
		}
		t.Errorf("unexpected error: %v", err)
	}
	return got
}

func TestApply_Credit(t *testing.T) {
	t.Parallel()
	f := setupFixture(t, "0", "0")

	txn, err := f.apply(wallet.BizDeposit, testx.Uniq(), "100.5", "0")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	if !txn.BalanceAfter.Equal(testx.Dec("100.5")) {
		t.Errorf("balance_after = %s, want 100.5", txn.BalanceAfter)
	}
	f.assertWallet(t, "100.5", "0")
}

func TestApply_Debit(t *testing.T) {
	t.Parallel()
	t.Run("freeze then settle", func(t *testing.T) {
		t.Parallel()
		f, bizID := setupFixture(t, "100", "0"), testx.Uniq() // 同一張提現單號，用 biz_type 區分

		if _, err := f.apply(wallet.BizWithdrawFreeze, bizID, "-30", "+30"); err != nil {
			t.Fatalf("apply: %v", err)
		}
		f.assertWallet(t, "70", "30")

		if _, err := f.apply(wallet.BizWithdrawSettle, bizID, "0", "-30"); err != nil {
			t.Fatalf("apply: %v", err)
		}
		f.assertWallet(t, "70", "0")
	})

	t.Run("freeze then reject", func(t *testing.T) {
		t.Parallel()
		f, bizID := setupFixture(t, "100", "0"), testx.Uniq() // 同一張提現單號，用 biz_type 區分
		if _, err := f.apply(wallet.BizWithdrawFreeze, bizID, "-30", "+30"); err != nil {
			t.Fatalf("apply: %v", err)
		}
		f.assertWallet(t, "70", "30")

		if _, err := f.apply(wallet.BizWithdrawReject, bizID, "+30", "-30"); err != nil {
			t.Fatalf("apply: %v", err)
		}
		f.assertWallet(t, "100", "0")
	})
}

func TestApply_WalletNotFound(t *testing.T) {
	t.Parallel()
	f := setupFixture(t, "0", "0")
	err := f.db.Transaction(func(tx *gorm.DB) error {
		_, err := f.svc.Apply(context.Background(), tx, wallet.Change{
			MemberID:      f.memberID,
			Currency:      "USD", // 這個會員沒有 USD 錢包
			BalanceChange: testx.Dec("1"),
			BizType:       wallet.BizDeposit,
			BizID:         testx.Uniq(),
		})
		return err
	})
	if !errors.Is(err, wallet.ErrWalletNotFound) {
		t.Fatalf("err = %v, want ErrWalletNotFound", err)
	}
}

func TestApply_Insufficient_RollsBack(t *testing.T) {
	t.Parallel()
	t.Run("balance insufficient", func(t *testing.T) {
		t.Parallel()
		f := setupFixture(t, "50", "0")

		_, err := f.apply(wallet.BizManualAdjust, testx.Uniq(), "-100", "0")

		if !errors.Is(err, wallet.ErrInsuffientBalance) {
			t.Fatalf("err = %v, want %v", err, wallet.ErrInsuffientBalance)
		}
		f.assertWallet(t, "50", "0")
		// Apply 是先 insert 帳變再檢查的，rollback 之後這筆一定要不見
		if n := len(f.loadTnxs(t)); n != 0 {
			t.Errorf("txn count = %d, want 0", n)
		}
	})

	t.Run("frozen insufficient", func(t *testing.T) {
		t.Parallel()
		f := setupFixture(t, "100", "0")

		_, err := f.apply(wallet.BizManualAdjust, testx.Uniq(), "0", "-10")

		if !errors.Is(err, wallet.ErrInsuffientFrozen) {
			t.Fatalf("err = %v, want %v", err, wallet.ErrInsuffientFrozen)
		}
		f.assertWallet(t, "100", "0")

		// Apply 是先 insert 帳變再檢查的，rollback 之後這筆一定要不見
		if n := len(f.loadTnxs(t)); n != 0 {
			t.Errorf("txn count = %d, want 0", n)
		}
	})
}

func TestApply_DuplicateBiz(t *testing.T) {
	t.Parallel()
	f, bizID := setupFixture(t, "0", "0"), testx.Uniq()
	if _, err := f.apply(wallet.BizDeposit, bizID, "100", "0"); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := f.apply(wallet.BizDeposit, bizID, "100", "0"); !errors.Is(err, wallet.ErrDuplicateBiz) {
		t.Fatalf("second err = %v, want ErrDuplicateBiz", err)
	}
	f.assertWallet(t, "100", "0") // 只入帳一次
}

func TestApply_ConcurrentDebit(t *testing.T) {
	t.Parallel()
	f := setupFixture(t, "100", "0")

	const workers = 50 // 每條扣 20，餘額 100 → 只能有 5 條成功
	errs := testx.RunConcurrently(workers, func() error {
		_, err := f.apply(wallet.BizManualAdjust, testx.Uniq(), "-20", "0")
		return err
	})

	got := tally(t, errs, wallet.ErrInsuffientBalance)
	if got[nil] != 5 || got[wallet.ErrInsuffientBalance] != workers-5 {
		t.Errorf("ok=%d / insuffient=%d, want 5/%d", got[nil], got[wallet.ErrInsuffientBalance], workers-10)
	}
	f.assertWallet(t, "0", "0")

	// 對帳：照 id 順序累加 change，每一筆的 balance_after 都要對得上。
	// 這只在「insert 帳變的時候還拿著錢包行鎖」才成立，等於順便驗證了鎖的範圍
	bal := testx.Dec("100")
	for _, x := range f.loadTnxs(t) {
		bal = bal.Add(x.BalanceChange)
		if !x.BalanceAfter.Equal(bal) {
			t.Errorf("txn %d: balance_after = %s, want %s", x.ID, x.BalanceAfter, bal)
		}
	}
}

func TestApply_ConcurrentSameBizID(t *testing.T) {
	t.Parallel()
	f, bizID := setupFixture(t, "0", "0"), testx.Uniq()

	const workers = 20 // 模擬第三方回調重送同一張單
	errs := testx.RunConcurrently(workers, func() error {
		_, err := f.apply(wallet.BizDeposit, bizID, "10", "0")
		return err
	})

	got := tally(t, errs, wallet.ErrDuplicateBiz)
	if got[nil] != 1 || got[wallet.ErrDuplicateBiz] != workers-1 {
		t.Errorf("ok=%d / dup = %d, want 1/%d", got[nil], got[wallet.ErrDuplicateBiz], workers-1)
	}
	f.assertWallet(t, "10", "0")
}
