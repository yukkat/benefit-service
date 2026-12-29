package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukkat/benefit-service/internal/middleware"
	"github.com/yukkat/benefit-service/internal/repository"
)

// withdrawRequest — тело запроса на списание баллов.
type withdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

// GetBalance — GET /api/user/balance.
func (h *Handler) GetBalance(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	balance, err := h.storage.GetBalance(r.Context(), userID)
	if err != nil {
		h.internalError(w, "get balance", err)
		return
	}

	h.sendJSON(w, balance)
}

// Withdraw — POST /api/user/balance/withdraw.
func (h *Handler) Withdraw(w http.ResponseWriter, r *http.Request) {
	var req withdrawRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodySize)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if req.Sum <= 0 {
		http.Error(w, "sum must be positive", http.StatusBadRequest)
		return
	}

	if !isValidOrderNumber(req.Order) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}

	userID := middleware.UserIDFromContext(r.Context())

	err := h.storage.Withdraw(r.Context(), userID, req.Order, req.Sum)
	if errors.Is(err, repository.ErrNotEnoughFunds) {
		http.Error(w, "not enough funds", http.StatusPaymentRequired)
		return
	}
	if err != nil {
		h.internalError(w, "withdraw", err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// GetWithdrawals — GET /api/user/withdrawals.
func (h *Handler) GetWithdrawals(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	withdrawals, err := h.storage.GetWithdrawals(r.Context(), userID)
	if err != nil {
		h.internalError(w, "get withdrawals", err)
		return
	}

	if len(withdrawals) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	h.sendJSON(w, withdrawals)
}

// sendJSON отвечает 200 и отдаёт data в виде JSON.
func (h *Handler) sendJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("encode response", slog.Any("error", err))
	}
}
