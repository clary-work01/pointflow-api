package withdraw_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/platform/dbtest"
	"github.com/clary-work01/pointflow-api/internal/platform/testx"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/clary-work01/pointflow-api/internal/withdraw"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	currency     = "TWD"
	initBalance  = "1000"
	AccountNo    = "1234567890123"
	reviewer     = int64(101)
	operatorA    = int64(201)
	operatorB    = int64(202)
	rejectReason = "test reject"
)

type fixture struct {
	db       *gorm.DB
	svc      *withdraw.Service
	memberID int64
	walletID int64
}

func setupFixture(t *testing.T) fixture {
	t.Helper()
	db := dbtest.DB(t)

	m := member.Member{Username: testx.Uniq(), Status: member.StatusActive}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}
	// 測試直接給餘額，不走充值流程
	w := wallet.Wallet{MemberID: m.ID, Currency: currency, Balance: testx.Dec(initBalance)}
	if err := db.Create(&w).Error; err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	memberSvc := member.NewService(member.NewRepo(db))
	walletSvc := wallet.NewService(wallet.NewRepo(db))
	return fixture{
		db:       db,
		svc:      withdraw.NewService(db, withdraw.NewRepo(db), memberSvc, walletSvc),
		memberID: m.ID,
		walletID: w.ID,
	}
}

func (f *fixture) input(amount string) withdraw.CreateInput {
	return withdraw.CreateInput{
		MemberID:    f.memberID,
		Currency:    currency,
		Amount:      testx.Dec(amount),
		BankName:    "測試銀行",
		AccountName: "王小明",
		AccountNo:   AccountNo,
	}
}

func (f *fixture) loadOrder(t *testing.T, id int64) *withdraw.Order {
	t.Helper()
	var o withdraw.Order
	err := f.db.Where("id = ?", id).Take(&o).Error
	if err != nil {
		t.Fatalf("load order: %v", err)
	}
	return &o
}

func (f *fixture) assertWallet(t *testing.T, wantBalance, wantFrozen string) {
	t.Helper()
	var w wallet.Wallet
	if err := f.db.First(&w, f.walletID).Error; err != nil {
		t.Fatalf("load wallet: %v", err)
	}
	if !w.Balance.Equal(testx.Dec(wantBalance)) || !w.Frozen.Equal(testx.Dec(wantFrozen)) {
		t.Errorf("wallet = balance %s / frozen %s, want %s / %s", w.Balance, w.Frozen, wantBalance, wantFrozen)
	}
}

func (f *fixture) assertTxnCount(t *testing.T, bizType wallet.BizType, orderNo string, want int64) {
	t.Helper()
	var n int64
	if err := f.db.Model(&wallet.WalletTxn{}).
		Where("biz_type = ? AND biz_id = ?", bizType, orderNo).
		Count(&n).Error; err != nil {
		t.Fatalf("count txns: %v", err)
	}
	if n != want {
		t.Errorf("%s txn count = %d, want %d", bizType, n, want)
	}
}

// 對帳不變式：錢包的 frozen = 進行中單據的 amount 總和
func (f *fixture) assertFrozenMatchesInflight(t *testing.T) {
	t.Helper()
	var w wallet.Wallet
	if err := f.db.First(&w, f.walletID).Error; err != nil {
		t.Fatalf("load wallet: %v", err)
	}
	var sum decimal.Decimal
	if err := f.db.Model(&withdraw.Order{}).
		Select("COALESCE(SUM(amount),0)").
		Where("member_id = ? AND currency = ? AND status IN ?", f.memberID, currency, withdraw.InflightStatuses).
		Row().Scan(&sum); err != nil {
		t.Fatalf("sum inflight: %v", err)
	}
	if !w.Frozen.Equal(sum) {
		t.Errorf("frozen = %s, inflight sum = %s, want same", w.Frozen, sum)
	}
}

func (f *fixture) assertStatus(t *testing.T, id int64, want withdraw.Status) {
	t.Helper()
	if got := f.loadOrder(t, id); got.Status != want {
		t.Errorf("status = %s, want %s", got.Status, want)
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100.5"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	got := f.loadOrder(t, o.ID)
	if got.Status != withdraw.StatusPendingReview ||
		!got.Amount.Equal(testx.Dec("100.5")) ||
		!got.ActualAmount.Equal(testx.Dec("100.5")) ||
		!got.Fee.IsZero() ||
		got.PayoutChannel != withdraw.PayoutChannelManual ||
		got.AccountNo != AccountNo {
		t.Errorf("order = %+v", got)
	}
	if got.ReviewerID != nil || got.OperatorID != nil || got.PaidAt != nil {
		t.Errorf("nullable fields should be NULL: %+v", got)
	}
	f.assertWallet(t, "899.5", "100.5")
	f.assertTxnCount(t, wallet.BizWithdrawFreeze, o.OrderNo, 1)
	f.assertFrozenMatchesInflight(t)
}

func TestCreate_InvalidInput(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	for _, amt := range []string{"0", "-1", "0.00001"} {
		if _, err := f.svc.Create(context.Background(), f.input(amt)); !errors.Is(err, withdraw.ErrInvalidAmount) {
			t.Errorf("amount %s: err = %v, want ErrInvalidAmount", amt, err)
		}
	}

	in := f.input("100")
	in.AccountNo = "   "
	if _, err := f.svc.Create(context.Background(), in); !errors.Is(err, withdraw.ErrInvalidPayee) {
		t.Errorf("blank account_no: err = %v, want ErrInvalidPayee", err)
	}

	in = f.input("100")
	in.AccountName = strings.Repeat("王", 65)
	if _, err := f.svc.Create(context.Background(), in); !errors.Is(err, withdraw.ErrInvalidPayee) {
		t.Errorf("long account_name: err = %v, want ErrInvalidPayee", err)
	}

	f.assertWallet(t, initBalance, "0")
}

func TestCreate_CurrencyNotSupported(t *testing.T) {
	t.Parallel()
	f := setupFixture(t) // 只建了 TWD 錢包

	in := f.input("100")
	in.Currency = "USD"
	if _, err := f.svc.Create(context.Background(), in); !errors.Is(err, withdraw.ErrCurrencyNotSupported) {
		t.Fatalf("err = %v, want ErrCurrencyNotSupported", err)
	}
}

func TestCreate_InsufficientBalance(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	_, err := f.svc.Create(context.Background(), f.input("1000.1"))
	if !errors.Is(err, wallet.ErrInsuffientBalance) {
		t.Fatalf("err = %v, want ErrInsuffientBalance", err)
	}

	// 整個交易 rollback：沒有單、沒有帳變、錢包不變
	var n int64
	f.db.Model(&withdraw.Order{}).Where("member_id = ?", f.memberID).Count(&n)
	if n != 0 {
		t.Errorf("order count = %d, want 0", n)
	}
	f.assertWallet(t, initBalance, "0")
}

func TestCreate_InProgress(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	_, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if _, err := f.svc.Create(context.Background(), f.input("100")); !errors.Is(err, withdraw.ErrWithdrawInProgress) {
		t.Fatalf("err = %v, want ErrWithdrawInProgress", err)
	}

	// 第二張被擋下，凍結也跟著 rollback
	f.assertWallet(t, "900", "100")
	f.assertFrozenMatchesInflight(t)
}

// 連點 / 併發送出：只能成功一張
func TestCreate_Concurrent(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	const workers = 10
	errs := testx.RunConcurrently(workers, func() error {
		if _, err := f.svc.Create(context.Background(), f.input("10")); err != nil {
			return err
		}
		return nil
	})

	var ok int
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, withdraw.ErrWithdrawInProgress):
		default:
			t.Errorf("worker %d: unexpected err %v", i, err)
		}
	}

	if ok != 1 {
		t.Errorf("success = %d, want 1", ok)
	}
	f.assertWallet(t, "990", "10")
	f.assertFrozenMatchesInflight(t)
}

func TestApprove(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100.5"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{reviewer, o.OrderNo}); err != nil {
		t.Fatal(err)
	}

	got := f.loadOrder(t, o.ID)
	if got.Status != withdraw.StatusApproved {
		t.Errorf("status = %s, want approved", got.Status)
	}
	if *got.ReviewerID != reviewer || got.ReviewedAt == nil {
		t.Errorf("reviewer = %d, want %d or reviewed_at can't be null", *got.ReviewerID, reviewer)
	}
}

func TestLocked_OnlyOperatorCanAct(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{
		AdminID: reviewer,
		OrderNo: o.OrderNo,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Lock(context.Background(), withdraw.AdminAction{
		AdminID: operatorA,
		OrderNo: o.OrderNo,
	}); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.MarkPaid(context.Background(), withdraw.PaidInput{
		AdminID:     operatorB,
		OrderNo:     o.OrderNo,
		PayoutRefNo: "X",
	}); !errors.Is(err, withdraw.ErrNotOperator) {
		t.Errorf("paid by B: err = %v, want ErrNotOperator", err)
	}
	byB := withdraw.AdminAction{AdminID: operatorB, OrderNo: o.OrderNo}
	if err := f.svc.Unlock(context.Background(), byB); !errors.Is(err, withdraw.ErrNotOperator) {
		t.Errorf("unlock by B: err = %v, want ErrNotOperator", err)
	}
	if err := f.svc.Reject(context.Background(), withdraw.RejectInput{
		AdminID: operatorB,
		OrderNo: o.OrderNo,
		Reason:  rejectReason,
	}); !errors.Is(err, withdraw.ErrNotOperator) {
		t.Errorf("reject by B: err = %v, want ErrNotOperator", err)
	}

	f.assertStatus(t, o.ID, withdraw.StatusProcessing)
	f.assertWallet(t, "900", "100")
}

// 兩個財務同時按「鎖單」：只能有一個成功
func TestLock_Concurrent(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100.5"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{
		AdminID: reviewer,
		OrderNo: o.OrderNo,
	}); err != nil {
		t.Fatal(err)
	}

	ops := make(chan int64, 2)
	ops <- operatorA
	ops <- operatorB
	errs := testx.RunConcurrently(2, func() error {
		return f.svc.Lock(context.Background(), withdraw.AdminAction{
			AdminID: <-ops,
			OrderNo: o.OrderNo})
	})

	var ok, conflict int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, withdraw.ErrInvalidStatus):
			conflict++
		default:
			t.Errorf("unexpected err %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Errorf("ok = %d, conflict = %d, want 1 / 1", ok, conflict)
	}
}

func TestFullFlow_Paid(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	steps := []struct {
		name string
		run  func() error
		want withdraw.Status
	}{
		{"approve", func() error {
			return f.svc.Approve(context.Background(), withdraw.AdminAction{
				AdminID: reviewer,
				OrderNo: o.OrderNo,
			})
		}, withdraw.StatusApproved},
		{"lock", func() error {
			return f.svc.Lock(context.Background(), withdraw.AdminAction{
				AdminID: operatorA,
				OrderNo: o.OrderNo,
			})
		}, withdraw.StatusProcessing},
		{"paid", func() error {
			return f.svc.MarkPaid(context.Background(), withdraw.PaidInput{
				AdminID:     operatorA,
				OrderNo:     o.OrderNo,
				PayoutRefNo: "BANK123",
			})
		}, withdraw.StatusPaid},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		f.assertStatus(t, o.ID, s.want)
		f.assertFrozenMatchesInflight(t)
	}

	got := f.loadOrder(t, o.ID)
	if got.ReviewerID == nil || *got.ReviewerID != reviewer ||
		got.OperatorID == nil || *got.OperatorID != operatorA ||
		got.PayoutRefNo == nil || *got.PayoutRefNo != "BANK123" ||
		got.PaidAt == nil {
		t.Errorf("audit fields = %+v", got)
	}
	f.assertWallet(t, "900", "0") // 錢真正離開平台
	f.assertTxnCount(t, wallet.BizWithdrawFreeze, o.OrderNo, 1)
	f.assertTxnCount(t, wallet.BizWithdrawSettle, o.OrderNo, 1)

	// paid 是終態：不能再退
	err = f.svc.Reject(context.Background(), withdraw.RejectInput{AdminID: operatorA, OrderNo: o.OrderNo, Reason: rejectReason})
	if !errors.Is(err, withdraw.ErrInvalidStatus) {
		t.Errorf("reject paid: err = %v, want ErrInvalidStatus", err)
	}
}

func TestUnlock_ThenOtherOperatorTakesOver(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{AdminID: reviewer, OrderNo: o.OrderNo}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Lock(context.Background(), withdraw.AdminAction{AdminID: operatorA, OrderNo: o.OrderNo}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Unlock(context.Background(), withdraw.AdminAction{AdminID: operatorA, OrderNo: o.OrderNo}); err != nil {
		t.Fatalf("unlock: %v", err)
	}

	got := f.loadOrder(t, o.ID)
	if got.Status != withdraw.StatusApproved || got.OperatorID != nil || got.LockedAt != nil {
		t.Errorf("after unlock = %+v", got)
	}

	if err := f.svc.Lock(context.Background(), withdraw.AdminAction{AdminID: operatorB, OrderNo: o.OrderNo}); err != nil {
		t.Fatalf("lock by B: %v", err)
	}
	if err := f.svc.MarkPaid(context.Background(), withdraw.PaidInput{AdminID: operatorB, OrderNo: o.OrderNo, PayoutRefNo: "BANK456"}); err != nil {
		t.Fatalf("paid by B: %v", err)
	}
	f.assertWallet(t, "900", "0")
}

func TestCancel(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100.5"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Cancel(context.Background(), f.memberID, o.OrderNo); err != nil {
		t.Fatalf("cancel order: %v", err)
	}

	f.assertStatus(t, o.ID, withdraw.StatusCancelled)
	f.assertWallet(t, initBalance, "0")
	f.assertTxnCount(t, wallet.BizWithdrawReject, o.OrderNo, 1)

	// 取消後可以再申請
	_, err = f.svc.Create(context.Background(), f.input("100.5"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

}

func TestCancel_OtherMember(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Cancel(context.Background(), f.memberID+999999, o.OrderNo); !errors.Is(err, withdraw.ErrOrderNotFound) {
		t.Fatalf("err = %v, want ErrOrderNotFound", err)
	}

	f.assertStatus(t, o.ID, withdraw.StatusPendingReview)
}

func TestCancel_AfterApproved(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{AdminID: reviewer, OrderNo: o.OrderNo}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Cancel(context.Background(), f.memberID, o.OrderNo); !errors.Is(err, withdraw.ErrInvalidStatus) {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}

	f.assertWallet(t, "900", "100")
}

func TestReject(t *testing.T) {
	t.Parallel()

	// 三個可以退的狀態都要解凍
	approve := func(f *fixture, no string) error {
		return f.svc.Approve(context.Background(), withdraw.AdminAction{AdminID: reviewer, OrderNo: no})
	}
	cases := []struct {
		name  string
		setup func(f *fixture, orderNo string) error
	}{
		{"from pending_review", func(f *fixture, no string) error { return nil }},
		{"from approved", approve},
		{"from processing (出款失敗)", func(f *fixture, no string) error {
			if err := approve(f, no); err != nil {
				return err
			}
			return f.svc.Lock(context.Background(), withdraw.AdminAction{AdminID: operatorA, OrderNo: no})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := setupFixture(t)

			o, err := f.svc.Create(context.Background(), f.input("100"))
			if err != nil {
				t.Fatalf("create order: %v", err)
			}
			if err := tc.setup(&f, o.OrderNo); err != nil {
				t.Fatalf("setup: %v", err)
			}
			if err := f.svc.Reject(context.Background(), withdraw.RejectInput{
				AdminID: operatorA,
				OrderNo: o.OrderNo,
				Reason:  rejectReason,
			}); err != nil {
				t.Fatalf("reject: %v", err)
			}

			got := f.loadOrder(t, o.ID)
			if got.Status != withdraw.StatusRejected ||
				got.RejectReason == nil || *got.RejectReason != rejectReason ||
				got.ClosedAt == nil {
				t.Errorf("order = %+v", got)
			}
			f.assertWallet(t, initBalance, "0")
			f.assertTxnCount(t, wallet.BizWithdrawReject, o.OrderNo, 1)
		})
	}
}

// 同一張單「拒絕」跟「出款」同時發生：只能有一個成功，錢不能既退回又出款
func TestRejectVsPaid_Concurrent(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)

	o, err := f.svc.Create(context.Background(), f.input("100"))
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := f.svc.Approve(context.Background(), withdraw.AdminAction{AdminID: reviewer, OrderNo: o.OrderNo}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Lock(context.Background(), withdraw.AdminAction{AdminID: operatorA, OrderNo: o.OrderNo}); err != nil {
		t.Fatal(err)
	}

	actions := make(chan func() error, 2)
	actions <- func() error {
		return f.svc.MarkPaid(context.Background(), withdraw.PaidInput{AdminID: operatorA, OrderNo: o.OrderNo, PayoutRefNo: "BANK789"})
	}
	actions <- func() error {
		return f.svc.Reject(context.Background(), withdraw.RejectInput{AdminID: operatorA, OrderNo: o.OrderNo, Reason: rejectReason})
	}
	errs := testx.RunConcurrently(2, func() error { return (<-actions)() })

	var ok, conflict int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, withdraw.ErrInvalidStatus):
			conflict++
		default:
			t.Errorf("unexpected err %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Errorf("ok = %d, conflict = %d, want 1 / 1", ok, conflict)
	}

	switch f.loadOrder(t, o.ID).Status {
	case withdraw.StatusPaid:
		f.assertWallet(t, "900", "0")
	case withdraw.StatusRejected:
		f.assertWallet(t, "1000", "0")
	default:
		t.Errorf("unexpected final status")
	}
}
