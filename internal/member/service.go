package member

import (
	"context"
	"fmt"
)

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// EnsureActive 確認會員存在且狀態為 active。
// 只做讀取不加鎖：用在「建單前的前置檢查」，允許極短時間的 race。
func (s *Service) EnsureActive(ctx context.Context, id int64) error {
	m, err := s.repo.findByID(ctx, id)
	if err != nil {
		return err
	}
	if m.Status != StatusActive {
		return fmt.Errorf("%w: member=%d status=%s", ErrMemberInactive, id, m.Status)
	}
	return nil
}
