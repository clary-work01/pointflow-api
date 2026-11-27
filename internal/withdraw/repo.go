package withdraw

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

// hasInflight 查這個錢包有沒有進行中（錢還凍結著）的單。
// 刻意用一般讀、不加 FOR UPDATE
func (r *Repo) hasInflight(db *gorm.DB, memberID int64, currency string) (bool, error) {
	var n int64
	err := db.Model(&Order{}).
		Where("member_id = ? AND currency = ? AND status IN ?", memberID, currency, InflightStatuses).
		Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("check inflight withdraw: %w", err)
	}
	return n > 0, nil
}

func (r *Repo) insert(db *gorm.DB, o *Order) error {
	err := db.Create(o).Error
	// 除了 PK 只有 uk_order_no 一個唯一鍵，1062 一定是撞單號
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateOrderNo
	}
	if err != nil {
		return fmt.Errorf("insert withdraw order: %w", err)
	}
	return nil
}

func (r *Repo) lockByOrderNo(db *gorm.DB, orderNo string) (*Order, error) {
	var o Order
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_no = ?", orderNo).
		Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock withdraw order: %w", err)
	}
	return &o, nil
}

// transitStatus 是所有狀態轉換的唯一入口：WHERE 帶上 from 狀態，
func (r *Repo) transitStatus(db *gorm.DB, id int64, from, to Status, fields map[string]any) error {
	updates := map[string]any{"status": to}
	for k, v := range fields {
		updates[k] = v
	}

	res := db.Model(&Order{}).
		Where("id = ? AND status = ?", id, from).
		Updates(updates)
	if res.Error != nil {
		return fmt.Errorf("update withdraw %d %s->%s: %w", id, from, to, res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrInvalidStatus
	}
	return nil
}
