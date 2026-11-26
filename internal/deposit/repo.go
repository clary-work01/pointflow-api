package deposit

import (
	"errors"
	"fmt"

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
	// deposit_orders 除了 PK 只有 uk_order_no 一個唯一鍵，所以 1062 一定是撞單號
	// （之後如果加了別的唯一鍵，這裡要改成判斷 key 名稱）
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
			"channel_ref_no": channelRefNo,
		})

	if res.Error != nil {
		return fmt.Errorf("mark deposit success: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrInvalidStatus
	}
	return nil
}
