package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"transactions-routine/internal/money"
	"transactions-routine/internal/transaction"
)

// TransactionRepository is the Postgres transaction.Repository.
type TransactionRepository struct {
	pool *pgxpool.Pool
}

// NewTransactionRepository creates a TransactionRepository.
func NewTransactionRepository(pool *pgxpool.Pool) *TransactionRepository {
	return &TransactionRepository{pool: pool}
}

// Create inserts t and returns what Postgres actually stored. That matters
// for event_date, which gets truncated to microseconds.
//
// We rely on the FK to catch a missing account instead of looking it up
// first, which would race. The amount goes in and out as text so pgx never
// turns it into a float.
func (r *TransactionRepository) Create(ctx context.Context, t transaction.Transaction) (transaction.Transaction, error) {
	var amount string
	err := r.pool.QueryRow(ctx,
		`INSERT INTO transactions (account_id, operation_type_id, amount, event_date)
		 VALUES ($1, $2, $3::numeric, $4)
		 RETURNING transaction_id, amount::text, event_date`,
		t.AccountID, int(t.OperationType), t.Amount.String(), t.EventDate,
	).Scan(&t.ID, &amount, &t.EventDate)
	if isConstraintViolation(err, codeForeignKeyViolation, "transactions_account_id_fkey") {
		return transaction.Transaction{}, transaction.ErrAccountNotFound
	}
	if err != nil {
		return transaction.Transaction{}, err
	}

	if t.Amount, err = money.Parse(amount); err != nil {
		return transaction.Transaction{}, fmt.Errorf("decode stored amount: %w", err)
	}
	t.EventDate = t.EventDate.UTC()
	return t, nil
}
