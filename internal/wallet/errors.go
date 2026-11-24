package wallet

import "errors"

var (
	ErrWalletNotFound    = errors.New("wallet not found")
	ErrDuplicateBiz      = errors.New("duplicate biz")
	ErrInvalidChange     = errors.New("invalid change")
	ErrInsuffientBalance = errors.New("insufficient balance")
	ErrInsuffientFrozen  = errors.New("insufficient frozen")
)
