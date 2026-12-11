// Package account manages cardholder accounts.
package account

import (
	"context"
	"errors"
	"fmt"
)

// MaxDocumentNumberLength is the max digits we accept for a document number.
// CPF is 11 and CNPJ is 14; 20 gives some slack for other countries.
const MaxDocumentNumberLength = 20

var (
	// ErrNotFound means there's no account with that ID.
	ErrNotFound = errors.New("account not found")
	// ErrDuplicateDocumentNumber means the document is already registered.
	// One account per cardholder.
	ErrDuplicateDocumentNumber = errors.New("an account with this document number already exists")
	// ErrInvalidDocumentNumber means the document isn't 1-20 ASCII digits.
	ErrInvalidDocumentNumber = fmt.Errorf("document_number must contain 1 to %d digits (0-9)", MaxDocumentNumberLength)
)

// Account is a cardholder account.
type Account struct {
	ID             int64
	DocumentNumber string
}

// Repository is the storage for accounts.
type Repository interface {
	// Create should return ErrDuplicateDocumentNumber on a duplicate.
	Create(ctx context.Context, documentNumber string) (Account, error)
	// Get should return ErrNotFound when the account doesn't exist.
	Get(ctx context.Context, id int64) (Account, error)
}

// Service holds the account business rules.
type Service struct {
	repo Repository
}

// NewService creates a Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Create validates the document number and opens the account.
func (s *Service) Create(ctx context.Context, documentNumber string) (Account, error) {
	if !validDocumentNumber(documentNumber) {
		return Account{}, ErrInvalidDocumentNumber
	}
	acc, err := s.repo.Create(ctx, documentNumber)
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	return acc, nil
}

// Get looks up an account by ID.
func (s *Service) Get(ctx context.Context, id int64) (Account, error) {
	if id <= 0 { // can't exist, skip the DB round trip
		return Account{}, ErrNotFound
	}
	acc, err := s.repo.Get(ctx, id)
	if err != nil {
		return Account{}, fmt.Errorf("get account %d: %w", id, err)
	}
	return acc, nil
}

// Don't swap this for unicode.IsDigit, it lets through things like "٣".
func validDocumentNumber(s string) bool {
	if s == "" || len(s) > MaxDocumentNumberLength {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
