package account_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"transactions-routine/internal/account"
)

// fakeRepository is an in-memory account.Repository.
type fakeRepository struct {
	byID  map[int64]account.Account
	calls int
	err   error // when set, returned by every call
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{byID: map[int64]account.Account{}}
}

func (r *fakeRepository) Create(_ context.Context, documentNumber string) (account.Account, error) {
	r.calls++
	if r.err != nil {
		return account.Account{}, r.err
	}
	for _, a := range r.byID {
		if a.DocumentNumber == documentNumber {
			return account.Account{}, account.ErrDuplicateDocumentNumber
		}
	}
	a := account.Account{ID: int64(len(r.byID) + 1), DocumentNumber: documentNumber}
	r.byID[a.ID] = a
	return a, nil
}

func (r *fakeRepository) Get(_ context.Context, id int64) (account.Account, error) {
	r.calls++
	if r.err != nil {
		return account.Account{}, r.err
	}
	a, ok := r.byID[id]
	if !ok {
		return account.Account{}, account.ErrNotFound
	}
	return a, nil
}

func TestServiceCreate(t *testing.T) {
	t.Parallel()

	svc := account.NewService(newFakeRepository())
	got, err := svc.Create(t.Context(), "12345678900")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	want := account.Account{ID: 1, DocumentNumber: "12345678900"}
	if got != want {
		t.Errorf("Create() = %+v, want %+v", got, want)
	}
}

func TestServiceCreateRejectsInvalidDocumentNumber(t *testing.T) {
	t.Parallel()

	for _, doc := range []string{
		"", " ", "123.456.789-00", "1234567890a", " 12345678900", "١٢٣", "-1",
		strings.Repeat("1", account.MaxDocumentNumberLength+1),
	} {
		t.Run(doc, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepository()
			_, err := account.NewService(repo).Create(t.Context(), doc)
			if !errors.Is(err, account.ErrInvalidDocumentNumber) {
				t.Errorf("Create(%q) error = %v, want ErrInvalidDocumentNumber", doc, err)
			}
			if repo.calls != 0 {
				t.Errorf("repository called %d times for invalid input", repo.calls)
			}
		})
	}
}

func TestServiceCreateAcceptsBoundaryLengths(t *testing.T) {
	t.Parallel()

	for _, doc := range []string{"1", strings.Repeat("9", account.MaxDocumentNumberLength)} {
		if _, err := account.NewService(newFakeRepository()).Create(t.Context(), doc); err != nil {
			t.Errorf("Create(%q) error = %v", doc, err)
		}
	}
}

func TestServiceCreateDuplicate(t *testing.T) {
	t.Parallel()

	svc := account.NewService(newFakeRepository())
	if _, err := svc.Create(t.Context(), "12345678900"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(t.Context(), "12345678900")
	if !errors.Is(err, account.ErrDuplicateDocumentNumber) {
		t.Errorf("second Create() error = %v, want ErrDuplicateDocumentNumber", err)
	}
}

func TestServiceGet(t *testing.T) {
	t.Parallel()

	svc := account.NewService(newFakeRepository())
	created, err := svc.Create(t.Context(), "12345678900")
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != created {
		t.Errorf("Get() = %+v, want %+v", got, created)
	}
}

func TestServiceGetNotFound(t *testing.T) {
	t.Parallel()

	for _, id := range []int64{-1, 0, 42} {
		_, err := account.NewService(newFakeRepository()).Get(t.Context(), id)
		if !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Get(%d) error = %v, want ErrNotFound", id, err)
		}
	}
}

func TestServicePropagatesRepositoryErrors(t *testing.T) {
	t.Parallel()

	boom := errors.New("connection refused")
	svc := account.NewService(&fakeRepository{err: boom})

	if _, err := svc.Create(t.Context(), "123"); !errors.Is(err, boom) {
		t.Errorf("Create() error = %v, want %v", err, boom)
	}
	if _, err := svc.Get(t.Context(), 1); !errors.Is(err, boom) {
		t.Errorf("Get() error = %v, want %v", err, boom)
	}
}
