package httpx

import (
	"net/http"
)

// Error 是「要怎麼回給 client」的描述。
// feature 的 handler 負責把 domain error 轉成它，ErrorHandler 負責寫出去和 log
type Error struct {
	Status int
	Code   string
	Msg    string
	Err    error // 原始錯誤，只給 log 用，不會回給 client
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ":" + e.Err.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error {
	return e.Err
}

func BadRequest(err error) *Error {
	return &Error{
		Status: http.StatusBadRequest,
		Code:   "invalid_request",
		Msg:    "invalid request",
		Err:    err,
	}
}

func Unauthorized(err error) *Error {
	return &Error{
		Status: http.StatusUnauthorized,
		Code:   "unauthorized",
		Msg:    "unauthorized",
		Err:    err,
	}
}
