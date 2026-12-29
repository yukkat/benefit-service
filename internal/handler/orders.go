package handler

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/yukkat/benefit-service/internal/middleware"
	"github.com/yukkat/benefit-service/internal/repository"
)

// UploadOrder — POST /api/user/orders.
// В теле запроса — номер заказа обычным текстом.
func (h *Handler) UploadOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxOrderBodySize)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	number := strings.TrimSpace(string(body))
	if number == "" {
		http.Error(w, "order number is empty", http.StatusBadRequest)
		return
	}

	if !isValidOrderNumber(number) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}

	userID := middleware.UserIDFromContext(r.Context())

	err = h.storage.AddOrder(r.Context(), userID, number)
	if errors.Is(err, repository.ErrOrderUploadedByUser) {
		w.WriteHeader(http.StatusOK)
		return
	}
	if errors.Is(err, repository.ErrOrderUploadedByOther) {
		http.Error(w, "order was uploaded by another user", http.StatusConflict)
		return
	}
	if err != nil {
		h.internalError(w, "add order", err)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

// GetOrders — GET /api/user/orders.
func (h *Handler) GetOrders(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())

	orders, err := h.storage.GetOrders(r.Context(), userID)
	if err != nil {
		h.internalError(w, "get orders", err)
		return
	}

	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	h.sendJSON(w, orders)
}
