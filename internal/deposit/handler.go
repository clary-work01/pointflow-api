package deposit

import (
	"errors"
	"net/http"
	"time"

	"github.com/clary-work01/pointflow-api/internal/member"
	"github.com/clary-work01/pointflow-api/internal/payment"
	"github.com/clary-work01/pointflow-api/internal/platform/httpx"
	"github.com/clary-work01/pointflow-api/internal/platform/reqctx"
	"github.com/clary-work01/pointflow-api/internal/wallet"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// member：會員路由（已經過登入 middleware）
// callback：金流路由（已經過驗簽 middleware）
func (h *Handler) RegisterRoutes(member *gin.RouterGroup) {
	member.POST("/deposits", h.create)
	member.GET("/deposits/:order_no", h.get)
}

// ---- request / response ----

type createReq struct {
	Currency string `json:"currency" binding:"required,len=3,uppercase"`
	// 合法性（> 0、最多 4 位小數）交給 service 的 wallet.ValidAmount 判斷，規則只寫一份
	// 接受 JSON 數字或字串；沒帶時是 0，會被 ValidAmount 擋成 invalid_amount
	Amount    decimal.Decimal `json:"amount"`
	PayMethod string          `json:"pay_method" binding:"required,max=32"`
}

type orderResp struct {
	OrderNo    string     `json:"order_no"`
	Status     string     `json:"status"`
	Currency   string     `json:"currency"`
	Amount     string     `json:"amount"` // 金額一律用字串回，避免前端 JS 的 float 精度問題
	PaidAmount *string    `json:"paid_amount"`
	CreatedAt  time.Time  `json:"created_at"`
	PayURL     *string    `json:"pay_url"`
	ExpiredAt  *time.Time `json:"expired_at"`
}

func toOrderResp(o *Order) orderResp {
	r := orderResp{
		OrderNo:   o.OrderNo,
		Status:    string(o.Status),
		Currency:  o.Currency,
		Amount:    o.Amount.StringFixed(wallet.AmountScale),
		CreatedAt: o.CreatedAt,
		PayURL:    o.PayURL,
		ExpiredAt: o.ExpiredAt,
	}

	if o.PaidAmount.Valid {
		s := o.PaidAmount.Decimal.StringFixed(wallet.AmountScale)
		r.PaidAmount = &s
	}
	return r
}

// ---- handlers ----

func (h *Handler) create(c *gin.Context) {
	memberID, ok := reqctx.MemberID(c.Request.Context())
	if !ok {
		// 路由沒掛登入 middleware，是程式設定錯誤 → 500
		c.Error(errors.New("deposit create: member id missing in context"))
		return
	}

	var req createReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(httpx.BadRequest(err))
		return
	}

	o, err := h.svc.Create(c.Request.Context(), CreateInput{
		MemberID:  memberID,
		Currency:  req.Currency,
		Amount:    req.Amount,
		PayMethod: req.PayMethod,
		ClientIP:  c.ClientIP(),
	})
	if err != nil {
		c.Error(toHTTPError(err))
		return
	}

	c.JSON(http.StatusCreated, toOrderResp(o))
}

func (h *Handler) get(c *gin.Context) {
	memberID, ok := reqctx.MemberID(c.Request.Context())
	if !ok {
		// 路由沒掛登入 middleware，是程式設定錯誤 → 500
		c.Error(errors.New("deposit get: member id missing in context"))
		return
	}

	o, err := h.svc.Get(c.Request.Context(), memberID, c.Param("order_no"))
	if err != nil {
		c.Error(toHTTPError(err))
		return
	}

	c.JSON(http.StatusOK, toOrderResp(o))
}

// ---- error mapping ----

// toHTTPError 只把「預期中的」domain error 對應成 4xx。
// 其他錯誤原樣回傳，ErrorHandler 會當成 500 並 log ERROR。
// 例如 Confirm 時 wallet.ErrWalletNotFound：建單時錢包應該已經存在，到回調才發現沒有，是資料問題，要被告警，所以讓它走 500。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidAmount):
		return &httpx.Error{
			Status: http.StatusBadRequest,
			Code:   "invalid_amount",
			Msg:    "amount must be positive with at most 4 decimal places",
			Err:    err,
		}
	case errors.Is(err, ErrOrderNotFound):
		return &httpx.Error{
			Status: http.StatusNotFound,
			Code:   "order_not_found",
			Msg:    "order not found",
			Err:    err,
		}
	// 會員已經付錢、平台卻沒入帳，正是客訴和對帳最常出事的地方
	case errors.Is(err, ErrInvalidStatus):
		return &httpx.Error{
			Status: http.StatusInternalServerError,
			Code:   "invalid_status",
			Msg:    "order status does not allow this operation",
			Err:    err,
		}
	case errors.Is(err, ErrAmountMismatch):
		return &httpx.Error{
			Status: http.StatusInternalServerError,
			Code:   "amount_mismatch",
			Msg:    "paid amount does not match order amount",
			Err:    err,
		}
	case errors.Is(err, ErrCurrencyNotSupported):
		return &httpx.Error{
			Status: http.StatusBadRequest,
			Code:   "currency_not_supported",
			Msg:    "currency not supported",
			Err:    err,
		}
	case errors.Is(err, member.ErrMemberInactive):
		return &httpx.Error{
			Status: http.StatusForbidden,
			Code:   "member_inactive",
			Msg:    "member is not active",
			Err:    err,
		}
	case errors.Is(err, ErrCallbackConflict):
		return &httpx.Error{
			Status: http.StatusInternalServerError,
			Code:   "callback_conflict",
			Msg:    "callback conflicts with confirmed order",
			Err:    err,
		}
	case errors.Is(err, payment.ErrNoAvailableChannel):
		return &httpx.Error{
			Status: http.StatusUnprocessableEntity,
			Code:   "no_available_channel",
			Msg:    "no payment channel available for this amount or method",
			Err:    err,
		}
	case errors.Is(err, payment.ErrInvalidAmount):
		return &httpx.Error{
			Status: http.StatusBadRequest,
			Code:   "invalid_amount",
			Msg:    "amount precision not supported by payment channel",
			Err:    err,
		}
	case errors.Is(err, payment.ErrProviderRejected):
		return &httpx.Error{
			Status: http.StatusBadGateway,
			Code:   "payment_unavailable",
			Msg:    "payment provider unavailable, please try again",
			Err:    err,
		}
	}

	return err
}
