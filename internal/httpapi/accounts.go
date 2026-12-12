package httpapi

import (
	"net/http"
	"strconv"

	"transactions-routine/internal/account"
)

type createAccountRequest struct {
	DocumentNumber string `json:"document_number"`
}

type accountResponse struct {
	AccountID      int64  `json:"account_id"`
	DocumentNumber string `json:"document_number"`
}

func newAccountResponse(a account.Account) accountResponse {
	return accountResponse{AccountID: a.ID, DocumentNumber: a.DocumentNumber}
}

func (h *handler) createAccount(w http.ResponseWriter, r *http.Request) {
	var req createAccountRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	acc, err := h.accounts.Create(r.Context(), req.DocumentNumber)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	w.Header().Set("Location", "/accounts/"+strconv.FormatInt(acc.ID, 10))
	writeJSON(w, http.StatusCreated, newAccountResponse(acc))
}

func (h *handler) getAccount(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("accountId")
	id, err := strconv.ParseInt(raw, 10, 64)
	// ParseInt happily takes "+5" and "007"; we don't want multiple URLs per account.
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		writeProblem(w, http.StatusBadRequest, "accountId must be a positive integer")
		return
	}

	acc, err := h.accounts.Get(r.Context(), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newAccountResponse(acc))
}
