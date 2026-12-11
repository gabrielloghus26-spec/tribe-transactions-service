package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"transactions-routine/internal/account"
)

// AccountRepository is the Postgres account.Repository.
type AccountRepository struct {
	pool *pgxpool.Pool
}

// NewAccountRepository creates an AccountRepository.
func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{pool: pool}
}

// Create inserts the account. No "SELECT first" check here on purpose, it
// races. The unique constraint does the work.
func (r *AccountRepository) Create(ctx context.Context, documentNumber string) (account.Account, error) {
	a := account.Account{DocumentNumber: documentNumber}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO accounts (document_number) VALUES ($1) RETURNING account_id`,
		documentNumber,
	).Scan(&a.ID)
	if isConstraintViolation(err, codeUniqueViolation, "accounts_document_number_key") {
		return account.Account{}, account.ErrDuplicateDocumentNumber
	}
	if err != nil {
		return account.Account{}, err
	}
	return a, nil
}

// Get fetches an account by ID.
func (r *AccountRepository) Get(ctx context.Context, id int64) (account.Account, error) {
	var a account.Account
	err := r.pool.QueryRow(ctx,
		`SELECT account_id, document_number FROM accounts WHERE account_id = $1`,
		id,
	).Scan(&a.ID, &a.DocumentNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Account{}, account.ErrNotFound
	}
	if err != nil {
		return account.Account{}, err
	}
	return a, nil
}
