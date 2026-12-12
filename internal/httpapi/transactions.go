package httpapi

import (
	"net/http"
	"time"

	"transactions-routine/internal/money"
	"transactions-routine/internal/transaction"
)

type createTransactionRequest struct {
	AccountID       int64        `json:"account_id"`
	OperationTypeID int          `json:"operation_type_id"`
	Amount          money.Amount `json:"amount"`
}

type transactionResponse struct {
	TransactionID   int64        `json:"transaction_id"`
	AccountID       int64        `json:"account_id"`
	OperationTypeID int          `json:"operation_type_id"`
	Amount          money.Amount `json:"amount"`
	EventDate       time.Time    `json:"event_date"`
}

func (h *handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req createTransactionRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	t, err := h.transactions.Create(r.Context(), transaction.CreateInput{
		AccountID:     req.AccountID,
		OperationType: transaction.OperationType(req.OperationTypeID),
		Amount:        req.Amount,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, transactionResponse{
		TransactionID:   t.ID,
		AccountID:       t.AccountID,
		OperationTypeID: int(t.OperationType),
		Amount:          t.Amount,
		EventDate:       t.EventDate,
	})
}
