package member

import "errors"

var (
	ErrMemberNotFound = errors.New("member not found")
	ErrMemberInactive = errors.New("member inactive")
)
