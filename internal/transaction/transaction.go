// Package transaction handles recording account transactions.
package transaction

import (
	"context"
	"errors"
	"fmt"
	"time"

	"transactions-routine/internal/money"
)

// Validation errors. Their messages go straight back to API clients, so keep
// them readable.
var (
	// ErrInvalidAccountID is returned for account IDs <= 0.
	ErrInvalidAccountID = errors.New("account_id must be a positive integer")
	// ErrInvalidOperationType is returned for unknown operation types.
	ErrInvalidOperationType = errors.New("operation_type_id must be one of 1 (Normal Purchase), 2 (Purchase with installments), 3 (Withdrawal) or 4 (Credit Voucher)")
	// ErrInvalidAmount is returned for amounts <= 0.
	ErrInvalidAmount = errors.New("amount must be greater than zero; its sign is derived from operation_type_id")
	// ErrAccountNotFound is returned when account_id doesn't exist.
	ErrAccountNotFound = errors.New("account not found")
)

// Transaction is a stored transaction.
type Transaction struct {
	ID            int64
	AccountID     int64
	OperationType OperationType
	Amount        money.Amount // signed: debits < 0, credits > 0
	EventDate     time.Time
}

// Repository is the storage for transactions.
type Repository interface {
	// Create should return ErrAccountNotFound if the account is missing, and
	// return the row as actually stored (ID filled in).
	Create(ctx context.Context, t Transaction) (Transaction, error)
}

// CreateInput is what callers send to create a transaction.
type CreateInput struct {
	AccountID     int64
	OperationType OperationType
	// Always positive. The service picks the sign from OperationType so
	// clients can't get it wrong.
	Amount money.Amount
}

func (in CreateInput) validate() error {
	switch {
	case in.AccountID <= 0:
		return ErrInvalidAccountID
	case !in.OperationType.Valid():
		return ErrInvalidOperationType
	case in.Amount <= 0:
		return ErrInvalidAmount
	default:
		return nil
	}
}

// Service holds the transaction business rules.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService creates a Service. now is there so tests can pin the clock;
// pass time.Now otherwise.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Create validates the input, flips the sign for debits and stores it.
func (s *Service) Create(ctx context.Context, in CreateInput) (Transaction, error) {
	if err := in.validate(); err != nil {
		return Transaction{}, err
	}

	amount := in.Amount
	if in.OperationType.IsDebit() {
		amount = -amount
	}

	t, err := s.repo.Create(ctx, Transaction{
		AccountID:     in.AccountID,
		OperationType: in.OperationType,
		Amount:        amount,
		EventDate:     s.now().UTC(),
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("create transaction: %w", err)
	}
	return t, nil
}
