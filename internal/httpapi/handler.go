// Package httpapi is the HTTP/JSON layer.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"transactions-routine/internal/account"
	"transactions-routine/internal/transaction"
)

// AccountService is what the handlers need from account.Service. Interface
// so the handler tests can stub it.
type AccountService interface {
	Create(ctx context.Context, documentNumber string) (account.Account, error)
	Get(ctx context.Context, id int64) (account.Account, error)
}

// TransactionService is what the handlers need from transaction.Service.
type TransactionService interface {
	Create(ctx context.Context, in transaction.CreateInput) (transaction.Transaction, error)
}

// HealthChecker is used by /healthz. In practice it's the pgx pool.
type HealthChecker interface {
	Ping(ctx context.Context) error
}

type handler struct {
	logger       *slog.Logger
	accounts     AccountService
	transactions TransactionService
	health       HealthChecker
}

// NewHandler sets up routes and middleware.
func NewHandler(logger *slog.Logger, accounts AccountService, transactions TransactionService, health HealthChecker) http.Handler {
	h := &handler{logger: logger, accounts: accounts, transactions: transactions, health: health}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", h.createAccount)
	mux.HandleFunc("GET /accounts/{accountId}", h.getAccount)
	mux.HandleFunc("POST /transactions", h.createTransaction)
	mux.HandleFunc("GET /healthz", h.healthz)

	// Order matters: recover has to sit inside the logger, otherwise the
	// panic skips the log line and we never see the 500.
	return logRequests(logger, recoverPanics(logger, mux))
}

func (h *handler) healthz(w http.ResponseWriter, r *http.Request) {
	if err := h.health.Ping(r.Context()); err != nil {
		h.logger.ErrorContext(r.Context(), "health check failed", "error", err)
		writeProblem(w, http.StatusServiceUnavailable, "database is unreachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
