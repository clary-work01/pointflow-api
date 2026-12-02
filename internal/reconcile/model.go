package reconcile

// MisMatch 是一筆對不上的紀錄
type MisMatch struct {
	Check  string // 哪一項檢查，例如 "wallet_vs_ledger"
	Ref    string // 哪一筆資料，例如 "wallet:12" / "deposit:<order_no>" / "withdraw:<order_no>" / "txn:345"
	Detail string // 差在哪裡
}
