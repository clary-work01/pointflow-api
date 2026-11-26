package deposit

import (
	"errors"
	"net/http"
	"time"

	"github.com/clary-work01/pointflow-api/internal/member"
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

func (h *Handler) RegisterCallbackRoutes(g *gin.RouterGroup) {
	g.POST("/deposits", h.callback)
}

// ---- request / response ----

type createReq struct {
	Currency string `json:"currency" binding:"required,len=3,uppercase"`
	// 合法性（> 0、最多 4 位小數）交給 service 的 wallet.ValidAmount 判斷，規則只寫一份
	// 接受 JSON 數字或字串；沒帶時是 0，會被 ValidAmount 擋成 invalid_amount
	Amount decimal.Decimal `json:"amount"`
}

type callbackReq struct {
	OrderNo      string          `json:"order_no" binding:"required,max=32"`
	PaidAmount   decimal.Decimal `json:"paid_amount"`
	ChannelRefNo string          `json:"channel_ref_no" binding:"required,max=64"`
}

type orderResp struct {
	OrderNo    string    `json:"order_no"`
	Status     string    `json:"status"`
	Currency   string    `json:"currency"`
	Amount     string    `json:"amount"` // 金額一律用字串回，避免前端 JS 的 float 精度問題
	PaidAmount *string   `json:"paid_amount"`
	CreatedAt  time.Time `json:"created_at"`
}

func toOrderResp(o *Order) orderResp {
	r := orderResp{
		OrderNo:   o.OrderNo,
		Status:    string(o.Status),
		Currency:  o.Currency,
		Amount:    o.Amount.StringFixed(wallet.AmountScale),
		CreatedAt: o.CreatedAt,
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
		MemberID: memberID,
		Currency: req.Currency,
		Amount:   req.Amount,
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

func (h *Handler) callback(c *gin.Context) {
	var req callbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(httpx.BadRequest(err))
		return
	}

	if err := h.svc.Confirm(c.Request.Context(), ConfirmInput{
		OrderNo:      req.OrderNo,
		PaidAmount:   req.PaidAmount,
		ChannelRefNo: req.ChannelRefNo,
	}); err != nil {
		c.Error(toHTTPError(err))
		return
	}

	// 第一次入帳和重送都會走到這裡，都回 200，金流才會停止重送。
	// 實際接金流時，這裡要照對方規格回應（很多家要求回純文字 "success"）。
	c.JSON(http.StatusOK, gin.H{"code": "OK"})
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
	}

	return err
}
