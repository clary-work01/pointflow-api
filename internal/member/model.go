package member

import "time"

type Member struct {
	ID        int64 `gorm:"primaryKey"`
	Username  string
	Status    int8
	CreatedAt time.Time
	UpdatedAt time.Time
}
