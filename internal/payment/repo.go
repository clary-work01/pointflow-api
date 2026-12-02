package payment

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repo struct {
}

func NewRepo() *Repo {
	return &Repo{}
}

// 三張表都要是 enabled：停一家支付商或一個商戶號，底下的通道就自動不參與路由
func (r *Repo) findCandidates(db *gorm.DB, dir Direction, currency, payMethod string, amount decimal.Decimal) ([]*Channel, error) {
	var chs []*Channel

	err := db.Table("payment_channels AS c").
		Select("c.*, p.code AS provider_code").
		Joins("JOIN payment_merchants AS m ON m.id = c.merchant_id AND m.status = ?", StatusEnabled).
		Joins("JOIN payment_providers AS p ON p.id = c.provider_id AND p.status = ?", StatusEnabled).
		Where("c.direction = ? AND c.currency = ? AND c.pay_method = ? AND c.status = ?",
			dir, currency, payMethod, StatusEnabled).
		Where("c.min_amount <= ? AND c.max_amount >= ? AND c.weight > 0", amount, amount).
		Find(&chs).Error

	if err != nil {
		return nil, fmt.Errorf("find payment channels: %w", err)
	}
	return chs, nil
}

func (r *Repo) findMerchant(db *gorm.DB, id int64) (*Merchant, error) {
	var m Merchant
	err := db.Where("id = ?", id).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: id=%d", ErrMerchantNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("find payment merchant: %w", err)
	}
	return &m, nil
}

func (r *Repo) findProvider(db *gorm.DB, id int64) (*Provider, error) {
	var p Provider
	err := db.Where("id = ?", id).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: id=%d", ErrProviderNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("find payment provider: %w", err)
	}
	return &p, nil
}

func (r *Repo) insertLog(db *gorm.DB, l *GatewayLog) error {
	if err := db.Create(l).Error; err != nil {
		return fmt.Errorf("insert gateway log: %w", err)
	}
	return nil
}
