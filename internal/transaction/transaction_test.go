package transaction_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"transactions-routine/internal/money"
	"transactions-routine/internal/transaction"
)

// fakeRepository is an in-memory transaction.Repository.
type fakeRepository struct {
	accounts map[int64]bool
	created  []transaction.Transaction
	err      error // when set, returned by Create
}

func (r *fakeRepository) Create(_ context.Context, t transaction.Transaction) (transaction.Transaction, error) {
	if r.err != nil {
		return transaction.Transaction{}, r.err
	}
	if !r.accounts[t.AccountID] {
		return transaction.Transaction{}, transaction.ErrAccountNotFound
	}
	t.ID = int64(len(r.created) + 1)
	r.created = append(r.created, t)
	return t, nil
}

var fixedNow = time.Date(2020, 1, 5, 9, 34, 18, 589322300, time.FixedZone("BRT", -3*60*60))

func newService(repo *fakeRepository) *transaction.Service {
	return transaction.NewService(repo, func() time.Time { return fixedNow })
}

func TestServiceCreateAppliesSignByOperationType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		op   transaction.OperationType
		want money.Amount
	}{
		{transaction.NormalPurchase, -5000},
		{transaction.PurchaseWithInstallments, -5000},
		{transaction.Withdrawal, -5000},
		{transaction.CreditVoucher, 5000},
	}
	for _, tt := range tests {
		t.Run(tt.op.String(), func(t *testing.T) {
			t.Parallel()
			repo := &fakeRepository{accounts: map[int64]bool{1: true}}

			got, err := newService(repo).Create(t.Context(), transaction.CreateInput{
				AccountID:     1,
				OperationType: tt.op,
				Amount:        5000,
			})
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			want := transaction.Transaction{
				ID:            1,
				AccountID:     1,
				OperationType: tt.op,
				Amount:        tt.want,
				EventDate:     fixedNow.UTC(),
			}
			if got != want {
				t.Errorf("Create() = %+v, want %+v", got, want)
			}
			if len(repo.created) != 1 || repo.created[0] != want {
				t.Errorf("persisted %+v, want [%+v]", repo.created, want)
			}
		})
	}
}

func TestServiceCreateValidatesInput(t *testing.T) {
	t.Parallel()

	valid := transaction.CreateInput{AccountID: 1, OperationType: transaction.CreditVoucher, Amount: 100}
	tests := []struct {
		name    string
		mutate  func(*transaction.CreateInput)
		wantErr error
	}{
		{"zero account", func(in *transaction.CreateInput) { in.AccountID = 0 }, transaction.ErrInvalidAccountID},
		{"negative account", func(in *transaction.CreateInput) { in.AccountID = -1 }, transaction.ErrInvalidAccountID},
		{"missing operation type", func(in *transaction.CreateInput) { in.OperationType = 0 }, transaction.ErrInvalidOperationType},
		{"unknown operation type", func(in *transaction.CreateInput) { in.OperationType = 5 }, transaction.ErrInvalidOperationType},
		{"zero amount", func(in *transaction.CreateInput) { in.Amount = 0 }, transaction.ErrInvalidAmount},
		{"negative amount", func(in *transaction.CreateInput) { in.Amount = -100 }, transaction.ErrInvalidAmount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &fakeRepository{accounts: map[int64]bool{1: true}}
			in := valid
			tt.mutate(&in)

			_, err := newService(repo).Create(t.Context(), in)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Create(%+v) error = %v, want %v", in, err, tt.wantErr)
			}
			if len(repo.created) != 0 {
				t.Errorf("persisted %d transactions for invalid input", len(repo.created))
			}
		})
	}
}

func TestServiceCreateAccountNotFound(t *testing.T) {
	t.Parallel()

	_, err := newService(&fakeRepository{}).Create(t.Context(), transaction.CreateInput{
		AccountID: 99, OperationType: transaction.Withdrawal, Amount: 100,
	})
	if !errors.Is(err, transaction.ErrAccountNotFound) {
		t.Errorf("Create() error = %v, want ErrAccountNotFound", err)
	}
}

func TestServiceCreatePropagatesRepositoryErrors(t *testing.T) {
	t.Parallel()

	boom := errors.New("connection refused")
	_, err := newService(&fakeRepository{err: boom}).Create(t.Context(), transaction.CreateInput{
		AccountID: 1, OperationType: transaction.Withdrawal, Amount: 100,
	})
	if !errors.Is(err, boom) {
		t.Errorf("Create() error = %v, want %v", err, boom)
	}
}

func TestOperationType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		op          transaction.OperationType
		valid       bool
		debit       bool
		description string
	}{
		{0, false, false, ""},
		{transaction.NormalPurchase, true, true, "Normal Purchase"},
		{transaction.PurchaseWithInstallments, true, true, "Purchase with installments"},
		{transaction.Withdrawal, true, true, "Withdrawal"},
		{transaction.CreditVoucher, true, false, "Credit Voucher"},
		{5, false, false, ""},
	}
	for _, tt := range tests {
		if got := tt.op.Valid(); got != tt.valid {
			t.Errorf("OperationType(%d).Valid() = %v, want %v", tt.op, got, tt.valid)
		}
		if got := tt.op.IsDebit(); got != tt.debit {
			t.Errorf("OperationType(%d).IsDebit() = %v, want %v", tt.op, got, tt.debit)
		}
		if got := tt.op.String(); got != tt.description {
			t.Errorf("OperationType(%d).String() = %q, want %q", tt.op, got, tt.description)
		}
	}
	if len(transaction.OperationTypes) != 4 {
		t.Errorf("OperationTypes has %d entries, want 4", len(transaction.OperationTypes))
	}
}
