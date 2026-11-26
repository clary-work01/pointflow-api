package deposit_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/clary-work01/pointflow-api/internal/deposit"
	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/platform/dbtest"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const currency = "TWD"

// 每個測試自己建一個會員 + 空錢包，互不干擾，所以可以 t.Parallel()
type fixture struct {
	db       *gorm.DB
	svc      *deposit.Service
	memberID int64
	walletID int64
}

func uniq() string                 { return strings.ReplaceAll(uuid.NewString(), "-", "") }
func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func setupFixture(t *testing.T) fixture {
	t.Helper()
	db := dbtest.DB(t)

	m := member.Member{Username: uniq(), Status: member.StatusActive}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}
	w := wallet.Wallet{MemberID: m.ID, Currency: currency}
	if err := db.Create(&w).Error; err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	memberSvc := member.NewService(member.NewRepo(db))
	walletSvc := wallet.NewService(wallet.NewRepo(db))
	return fixture{
		db:       db,
		svc:      deposit.NewService(db, deposit.NewRepo(), walletSvc, memberSvc),
		memberID: m.ID,
		walletID: w.ID,
	}
}

func (f *fixture) createOrder(t *testing.T, amount string) *deposit.Order {
	t.Helper()
	o, err := f.svc.Create(context.Background(), deposit.CreateInput{
		MemberID: f.memberID,
		Currency: currency,
		Amount:   dec(amount),
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	return o
}

func (f *fixture) confirm(orderNo, paid string) error {
	return f.svc.Confirm(context.Background(), deposit.ConfirmInput{
		OrderNo:      orderNo,
		PaidAmount:   dec(paid),
		ChannelRefNo: "CH" + orderNo,
	})
}

func (f *fixture) loadOrder(t *testing.T, id int64) deposit.Order {
	t.Helper()
	var o deposit.Order
	if err := f.db.Where("id = ?", id).Take(&o).Error; err != nil {
		t.Fatalf("load order: %v", err)
	}

	return o
}

func (f *fixture) assertBalance(t *testing.T, want string) {
	t.Helper()
	var w wallet.Wallet
	if err := f.db.First(&w, f.walletID).Error; err != nil {
		t.Fatalf("load wallet: %v", err)
	}
	if !w.Balance.Equal(dec(want)) {
		t.Errorf("balance = %s, want %s", w.Balance, want)
	}
}

func (f *fixture) assertTxnCount(t *testing.T, orderNo string, want int64) {
	t.Helper()
	var n int64
	if err := f.db.Model(&wallet.WalletTxn{}).
		Where("biz_type = ? AND biz_id = ?", wallet.BizDeposit, orderNo).
		Count(&n).Error; err != nil {

		t.Fatalf("count txns: %v", err)
	}

	if n != want {
		t.Errorf("deposit txn count = %d, want %d", n, want)
	}
}

func runConcurrently(n int, fn func() error) []error {
	var wg sync.WaitGroup
	errs := make([]error, n)
	start := make(chan struct{})

	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = fn()
		})

	}

	close(start)
	wg.Wait()
	return errs
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o := f.createOrder(t, "100.5")
	got := f.loadOrder(t, o.ID)
	if got.OrderNo != o.OrderNo || got.Status != deposit.StatusPending ||
		!got.Amount.Equal(dec("100.5")) {
		t.Errorf("order = %+v", got)
	}
	if got.PaidAmount.Valid {
		t.Errorf("paid_amount = %s, want NULL", got.PaidAmount.Decimal)
	}
	f.assertBalance(t, "0") // 建單不動錢包
}

func TestCreate_InvalidAmount(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	for _, amt := range []string{"0", "-1", "0.00001"} {
		_, err := f.svc.Create(context.Background(), deposit.CreateInput{
			MemberID: f.memberID,
			Currency: currency,
			Amount:   dec(amt),
		})
		if !errors.Is(err, deposit.ErrInvalidAmount) {
			t.Errorf("amount %s: err = %v, want ErrInvalidAmount", amt, err)
		}
	}

	// 被擋下的請求不能留下任何訂單
	var n int64
	if err := f.db.Model(&deposit.Order{}).
		Where("member_id = ?", f.memberID).
		Count(&n).Error; err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if n != 0 {
		t.Errorf("order count = %d, want 0", n)
	}
}

func TestCreate_MemberFrozen(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	if err := f.db.Model(&member.Member{}).
		Where("id = ?", f.memberID).
		Update("status", "frozen").Error; err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Create(context.Background(), deposit.CreateInput{
		MemberID: f.memberID,
		Currency: currency,
		Amount:   dec("100"),
	})
	if !errors.Is(err, member.ErrMemberInactive) {
		t.Fatalf("want ErrMemberInactive, got %v", err)
	}
}

func TestCreate_CurrencyNotSupported(t *testing.T) {
	t.Parallel()
	f := setupFixture(t) // 只建了 TWD 錢包
	_, err := f.svc.Create(context.Background(), deposit.CreateInput{
		MemberID: f.memberID,
		Currency: "USD",
		Amount:   dec("100"),
	})
	if !errors.Is(err, deposit.ErrCurrencyNotSupported) {
		t.Fatalf("want ErrCurrencyNotSupported, got %v", err)
	}
}

func TestConfirm(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100.5")

	if err := f.confirm(o.OrderNo, "100.5"); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	got := f.loadOrder(t, o.ID)
	if got.Status != deposit.StatusSuccess {
		t.Errorf("status = %s, want success", got.Status)
	}
	if !got.PaidAmount.Valid || !got.PaidAmount.Decimal.Equal(dec("100.5")) {
		t.Errorf("paid_amount = %v, want 100.5", got.PaidAmount)
	}
	if got.ChannelRefNo == nil || *got.ChannelRefNo != "CH"+o.OrderNo {
		t.Errorf("channel_ref_no = %v", got.ChannelRefNo)
	}
	f.assertBalance(t, "100.5")
	f.assertTxnCount(t, o.OrderNo, 1)
}

func TestConfirm_FailedOrder(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")
	if err := f.db.Model(&deposit.Order{}).
		Where("id = ?", o.ID).
		Update("status", deposit.StatusFailed).Error; err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	err := f.confirm(o.OrderNo, "100")

	if !errors.Is(err, deposit.ErrInvalidStatus) {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}
	if got := f.loadOrder(t, o.ID); got.Status != deposit.StatusFailed {
		t.Errorf("status = %s, want failed", got.Status)
	}
	f.assertBalance(t, "0")
	f.assertTxnCount(t, o.OrderNo, 0)
}

func TestConfirm_OrderNotFound(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	if err := f.confirm("D_NOT_EXISTS", "100"); !errors.Is(err, deposit.ErrOrderNotFound) {
		t.Fatalf("err = %v, want ErrOrderNotFound", err)
	}
}

// 金流方沒收到我們的 200，過一陣子重送同一張單
// 兩次送的 ChannelRefNo 和金額一樣
func TestConfirm_Resend(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")

	for i := range 3 {
		if err := f.confirm(o.OrderNo, "100"); err != nil {
			t.Fatalf("confirm #%d: %v", i+1, err)
		}
	}

	f.assertBalance(t, "100")
	f.assertTxnCount(t, o.OrderNo, 1)
}

// 兩次送的 ChannelRefNo 或 金額不同
func TestConfirm_ResendWithDifferentRef(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")
	ctx := context.Background()

	if err := f.svc.Confirm(ctx, deposit.ConfirmInput{
		OrderNo:      o.OrderNo,
		PaidAmount:   dec("100"),
		ChannelRefNo: "REF-1",
	}); err != nil {
		t.Fatal(err)
	}

	err := f.svc.Confirm(ctx, deposit.ConfirmInput{
		OrderNo:      o.OrderNo,
		PaidAmount:   dec("100"),
		ChannelRefNo: "REF-2",
	})
	if !errors.Is(err, deposit.ErrCallbackConflict) {
		t.Fatalf("want ErrCallbackConflict, got %v", err)
	}

	// 餘額只能入帳一次
	f.assertBalance(t, "100")
	f.assertTxnCount(t, o.OrderNo, 1)
}
func TestConfirm_ResendWithDifferentAmount(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")
	ctx := context.Background()

	if err := f.svc.Confirm(ctx, deposit.ConfirmInput{
		OrderNo:      o.OrderNo,
		PaidAmount:   dec("100"),
		ChannelRefNo: "REF-1",
	}); err != nil {
		t.Fatal(err)
	}

	err := f.svc.Confirm(ctx, deposit.ConfirmInput{
		OrderNo:      o.OrderNo,
		PaidAmount:   dec("200"),
		ChannelRefNo: "REF-1",
	})
	if !errors.Is(err, deposit.ErrCallbackConflict) {
		t.Fatalf("want ErrCallbackConflict, got %v", err)
	}

	// 餘額只能入帳一次
	f.assertBalance(t, "100")
	f.assertTxnCount(t, o.OrderNo, 1)
}

func TestConfirm_AmountMismatch(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")

	if err := f.confirm(o.OrderNo, "99.9999"); !errors.Is(err, deposit.ErrAmountMismatch) {
		t.Fatalf("err = %v, want ErrAmountMismatch", err)
	}

	// 整筆 rollback：單還是 pending、錢包沒動、沒有帳變
	if got := f.loadOrder(t, o.ID); got.Status != deposit.StatusPending {
		t.Errorf("status = %s, want pending", got.Status)
	}
	f.assertBalance(t, "0")
	f.assertTxnCount(t, o.OrderNo, 0)

	// 拒絕之後，正確金額的回調還是要能入帳
	if err := f.confirm(o.OrderNo, "100"); err != nil {
		t.Fatalf("confirm with correct amount: %v", err)
	}
	f.assertBalance(t, "100")
}

// 金流方同時打好幾次回調（或多台 API 同時處理同一張單）
func TestConfirm_Concurrent(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	o := f.createOrder(t, "100")

	const workers = 20
	errs := runConcurrently(workers, func() error {
		return f.confirm(o.OrderNo, "100")
	})

	// 行鎖讓大家排隊，後面的拿到鎖時已經是 success → 冪等回 nil
	// 所以「全部成功」才是對的；有人回 ErrDuplicateBiz 代表鎖沒鎖好、是靠 uk_biz 擋下來的
	for i, err := range errs {
		if err != nil {
			t.Errorf("worker %d: %v", i, err)
		}
	}

	if got := f.loadOrder(t, o.ID); got.Status != deposit.StatusSuccess {
		t.Errorf("status = %s, want success", got.Status)
	}
	f.assertBalance(t, "100")
	f.assertTxnCount(t, o.OrderNo, 1)
}

// 同一個會員的多張單同時回調：鎖的是不同的單，但最後會在同一個錢包排隊
func TestConfirm_ConcurrentDifferentOrders(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	const n = 10
	orders := make(chan string, n)
	for range n {
		orders <- f.createOrder(t, "10").OrderNo
	}

	const workers = 10
	errs := runConcurrently(workers, func() error {
		return f.confirm(<-orders, "10")
	})
	for i, err := range errs {
		if err != nil {
			t.Errorf("worker %d: %v", i, err)
		}
	}
	f.assertBalance(t, "100")
}
