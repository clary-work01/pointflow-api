package member

import "time"

type Status string

const (
	StatusActive Status = "active"
)

type Member struct {
	ID        int64 `gorm:"primaryKey"`
	Username  string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}
