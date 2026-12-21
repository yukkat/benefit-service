package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/yukkat/benefit-service/internal/repository"
)

// UploadOrder — POST /api/user/orders.
// В теле запроса — номер заказа обычным текстом.
func (h *Handler) UploadOrder(w http.ResponseWriter, r *http.Request) {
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

	userID := userIDFromContext(r.Context())

	err = repository.AddOrder(r.Context(), h.db, userID, number)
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
	userID := userIDFromContext(r.Context())

	orders, err := repository.GetOrders(r.Context(), h.db, userID)
	if err != nil {
		h.internalError(w, "get orders", err)
		return
	}

	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(orders); err != nil {
		h.logger.Error("encode orders", slog.Any("error", err))
	}
}
