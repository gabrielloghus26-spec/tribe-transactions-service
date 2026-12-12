//go:build integration

package postgres_test

import (
	"errors"
	"testing"
	"time"

	"transactions-routine/internal/account"
	"transactions-routine/internal/money"
	"transactions-routine/internal/postgres"
	"transactions-routine/internal/postgres/postgrestest"
	"transactions-routine/internal/transaction"
)

// The tests share one container; each test uses its own document numbers so
// they stay independent.

func TestRepositories(t *testing.T) {
	pool := postgrestest.NewPool(t)
	accounts := postgres.NewAccountRepository(pool)
	transactions := postgres.NewTransactionRepository(pool)

	t.Run("migrations are idempotent", func(t *testing.T) {
		if err := postgres.Migrate(t.Context(), pool); err != nil {
			t.Fatalf("second Migrate() error = %v", err)
		}
	})

	t.Run("operation types seeded match the domain", func(t *testing.T) {
		rows, err := pool.Query(t.Context(), `SELECT operation_type_id, description FROM operation_types ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()

		var got []transaction.OperationType
		for rows.Next() {
			var id int
			var description string
			if err := rows.Scan(&id, &description); err != nil {
				t.Fatal(err)
			}
			op := transaction.OperationType(id)
			if op.String() != description {
				t.Errorf("operation type %d: database description %q, domain %q", id, description, op.String())
			}
			got = append(got, op)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(transaction.OperationTypes) {
			t.Errorf("database has %v, domain has %v", got, transaction.OperationTypes)
		}
	})

	t.Run("create and get account", func(t *testing.T) {
		created, err := accounts.Create(t.Context(), "11111111111")
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if created.ID <= 0 || created.DocumentNumber != "11111111111" {
			t.Fatalf("Create() = %+v", created)
		}

		got, err := accounts.Get(t.Context(), created.ID)
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if got != created {
			t.Errorf("Get() = %+v, want %+v", got, created)
		}
	})

	t.Run("duplicate document number", func(t *testing.T) {
		if _, err := accounts.Create(t.Context(), "22222222222"); err != nil {
			t.Fatal(err)
		}
		_, err := accounts.Create(t.Context(), "22222222222")
		if !errors.Is(err, account.ErrDuplicateDocumentNumber) {
			t.Errorf("second Create() error = %v, want ErrDuplicateDocumentNumber", err)
		}
	})

	t.Run("concurrent duplicate document numbers: exactly one wins", func(t *testing.T) {
		const n = 10
		errs := make(chan error, n)
		for range n {
			go func() {
				_, err := accounts.Create(t.Context(), "44444444444")
				errs <- err
			}()
		}
		created := 0
		for range n {
			switch err := <-errs; {
			case err == nil:
				created++
			case !errors.Is(err, account.ErrDuplicateDocumentNumber):
				t.Errorf("Create() error = %v, want nil or ErrDuplicateDocumentNumber", err)
			}
		}
		if created != 1 {
			t.Errorf("%d concurrent creates succeeded, want exactly 1", created)
		}
	})

	t.Run("get missing account", func(t *testing.T) {
		_, err := accounts.Get(t.Context(), 987654321)
		if !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Get() error = %v, want ErrNotFound", err)
		}
	})

	t.Run("create transaction round-trips exact values", func(t *testing.T) {
		acc, err := accounts.Create(t.Context(), "33333333333")
		if err != nil {
			t.Fatal(err)
		}
		eventDate := time.Date(2020, 1, 1, 10, 32, 7, 719922299, time.UTC)

		for _, amount := range []money.Amount{-5000, -1, 12345, money.FromCents(-999999999999999999)} {
			in := transaction.Transaction{
				AccountID:     acc.ID,
				OperationType: transaction.NormalPurchase,
				Amount:        amount,
				EventDate:     eventDate,
			}
			got, err := transactions.Create(t.Context(), in)
			if err != nil {
				t.Fatalf("Create(%v) error = %v", amount, err)
			}
			if got.ID <= 0 {
				t.Errorf("Create(%v) ID = %d, want positive", amount, got.ID)
			}
			if got.Amount != amount {
				t.Errorf("Create(%v) stored amount %v", amount, got.Amount)
			}
			// PostgreSQL keeps microseconds; the returned value reflects that.
			if want := eventDate.Truncate(time.Microsecond); !got.EventDate.Equal(want) || got.EventDate.Location() != time.UTC {
				t.Errorf("Create(%v) event date %v, want %v", amount, got.EventDate, want)
			}
		}
	})

	t.Run("create transaction for missing account", func(t *testing.T) {
		_, err := transactions.Create(t.Context(), transaction.Transaction{
			AccountID:     987654321,
			OperationType: transaction.Withdrawal,
			Amount:        -100,
			EventDate:     time.Now(),
		})
		if !errors.Is(err, transaction.ErrAccountNotFound) {
			t.Errorf("Create() error = %v, want ErrAccountNotFound", err)
		}
	})
}
