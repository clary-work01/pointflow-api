package deposit

import (
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repo struct {
}

func NewRepo() *Repo {
	return &Repo{}
}

func (r *Repo) insert(db *gorm.DB, o *Order) error {
	err := db.Create(o).Error
	// deposit_orders 有兩個唯一鍵：uk_order_no、uk_merchant_ref(merchant_id, channel_ref_no)。
	// 建單時 channel_ref_no 一定是 NULL，MySQL 的 UNIQUE 允許多個 NULL，
	// 所以 insert 撞到 1062 只可能是 uk_order_no（撞單號）。
	// 如果之後建單就會寫入 channel_ref_no，或再加別的唯一鍵，這裡要改成用 key 名稱判斷。
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateOrderNo
	}
	if err != nil {
		return fmt.Errorf("insert deposit order: %w", err)
	}
	return nil
}

func (r *Repo) findByOrderNo(db *gorm.DB, memberID int64, orderNo string) (*Order, error) {
	var o Order
	err := db.Where("order_no = ? AND member_id = ?", orderNo, memberID).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find deposit order: %w", err)
	}
	return &o, nil
}

func (r *Repo) lockByOrderNo(db *gorm.DB, orderNo string) (*Order, error) {
	var o Order
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_no = ?", orderNo).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock deposit order: %w", err)
	}
	return &o, nil
}

func (r *Repo) markSuccess(db *gorm.DB, id int64, paidAmount decimal.Decimal, channelRefNo string) error {
	res := db.Model(&Order{}).
		Where("id = ? AND status = ?", id, StatusPending).
		Updates(map[string]any{
			"status":         StatusSuccess,
			"paid_amount":    paidAmount,
			"paid_at":        time.Now(),
			"channel_ref_no": channelRefNo,
		})

	if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
		// 同一個商戶的同一筆支付商流水，已經入帳到別張單
		return fmt.Errorf("%w: channel_ref_no %s already used", ErrCallbackConflict, channelRefNo)
	}
	if res.Error != nil {
		return fmt.Errorf("mark deposit success: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrInvalidStatus
	}
	return nil
}

func (r *Repo) markFailed(db *gorm.DB, id int64) error {
	res := db.Model(&Order{}).
		Where("id = ? AND status = ?", id, StatusPending).
		Update("status", StatusFailed)
	if res.Error != nil {
		return fmt.Errorf("mark deposit failed: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrInvalidStatus
	}
	return nil
}

func (r *Repo) setPayURL(db *gorm.DB, id int64, payURL string) error {
	if err := db.Model(&Order{}).
		Where("id = ?", id).
		Update("pay_url", payURL).Error; err != nil {
		return fmt.Errorf("set deposit pay url: %w", err)
	}
	return nil
}
