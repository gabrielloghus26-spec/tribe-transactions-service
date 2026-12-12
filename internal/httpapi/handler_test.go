package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"transactions-routine/internal/account"
	"transactions-routine/internal/httpapi"
	"transactions-routine/internal/money"
	"transactions-routine/internal/transaction"
)

// stubAccounts and stubTransactions let each test choose the service result.
type stubAccounts struct {
	create func(documentNumber string) (account.Account, error)
	get    func(id int64) (account.Account, error)
}

func (s stubAccounts) Create(_ context.Context, documentNumber string) (account.Account, error) {
	return s.create(documentNumber)
}

func (s stubAccounts) Get(_ context.Context, id int64) (account.Account, error) {
	return s.get(id)
}

type stubTransactions func(in transaction.CreateInput) (transaction.Transaction, error)

func (s stubTransactions) Create(_ context.Context, in transaction.CreateInput) (transaction.Transaction, error) {
	return s(in)
}

type stubHealth struct{ err error }

func (s stubHealth) Ping(context.Context) error { return s.err }

func unexpectedAccounts(t *testing.T) stubAccounts {
	return stubAccounts{
		create: func(string) (account.Account, error) {
			t.Error("unexpected call to AccountService.Create")
			return account.Account{}, nil
		},
		get: func(int64) (account.Account, error) {
			t.Error("unexpected call to AccountService.Get")
			return account.Account{}, nil
		},
	}
}

func unexpectedTransactions(t *testing.T) stubTransactions {
	return func(transaction.CreateInput) (transaction.Transaction, error) {
		t.Error("unexpected call to TransactionService.Create")
		return transaction.Transaction{}, nil
	}
}

type deps struct {
	accounts     httpapi.AccountService
	transactions httpapi.TransactionService
	health       httpapi.HealthChecker
}

func serve(t *testing.T, d deps, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	if d.accounts == nil {
		d.accounts = unexpectedAccounts(t)
	}
	if d.transactions == nil {
		d.transactions = unexpectedTransactions(t)
	}
	if d.health == nil {
		d.health = stubHealth{}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := httpapi.NewHandler(logger, d.accounts, d.transactions, d.health)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body)))
	return rec
}

// assertResponse checks the status, content type and JSON body (compared
// semantically, so formatting does not matter).
func assertResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, contentType, body string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != contentType {
		t.Errorf("Content-Type = %q, want %q", got, contentType)
	}
	var got, want any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, rec.Body)
	}
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatalf("bad expected JSON: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s, want %s", rec.Body, body)
	}
}

func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, detail string) {
	t.Helper()
	want, _ := json.Marshal(map[string]any{
		"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail,
	})
	if detail == "" {
		want, _ = json.Marshal(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status})
	}
	assertResponse(t, rec, status, "application/problem+json", string(want))
}

func TestCreateAccount(t *testing.T) {
	t.Parallel()

	accounts := stubAccounts{create: func(doc string) (account.Account, error) {
		return account.Account{ID: 7, DocumentNumber: doc}, nil
	}}
	rec := serve(t, deps{accounts: accounts}, http.MethodPost, "/accounts", `{"document_number": "12345678900"}`)

	assertResponse(t, rec, http.StatusCreated, "application/json", `{"account_id": 7, "document_number": "12345678900"}`)
	if got := rec.Header().Get("Location"); got != "/accounts/7" {
		t.Errorf("Location = %q, want /accounts/7", got)
	}
}

func TestCreateAccountErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		body       string
		serviceErr error
		wantStatus int
		wantDetail string
	}{
		{"empty body", ``, nil, 400, "request body must not be empty"},
		{"malformed JSON", `{"document_number": `, nil, 400, "request body contains malformed JSON"},
		{"syntax error", `{"document_number": "1",}`, nil, 400, "request body contains malformed JSON (at byte 25)"},
		{"not an object", `[]`, nil, 400, "request body must be a JSON object"},
		{"wrong type", `{"document_number": 123}`, nil, 400, "document_number must be a string"},
		{"unknown field", `{"documentNumber": "1"}`, nil, 400, `request body contains unknown field "documentNumber"`},
		{"two objects", `{"document_number": "1"}{}`, nil, 400, "request body must contain a single JSON object"},
		{"too large after first object", `{"document_number": "1"}` + strings.Repeat(" ", 70_000) + `{}`, nil, 413, "request body must not exceed 65536 bytes"},
		{"too large", `{"document_number": "` + strings.Repeat("1", 70_000) + `"}`, nil, 413, "request body must not exceed 65536 bytes"},
		{"invalid document", `{"document_number": "abc"}`, account.ErrInvalidDocumentNumber, 422, account.ErrInvalidDocumentNumber.Error()},
		{"duplicate", `{"document_number": "1"}`, account.ErrDuplicateDocumentNumber, 409, account.ErrDuplicateDocumentNumber.Error()},
		{"unexpected", `{"document_number": "1"}`, errors.New("db down: secret details"), 500, ""},
		{"client gone", `{"document_number": "1"}`, context.Canceled, 500, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := deps{}
			if tt.serviceErr != nil {
				d.accounts = stubAccounts{create: func(string) (account.Account, error) {
					return account.Account{}, tt.serviceErr
				}}
			}
			rec := serve(t, d, http.MethodPost, "/accounts", tt.body)
			assertProblem(t, rec, tt.wantStatus, tt.wantDetail)
		})
	}
}

func TestGetAccount(t *testing.T) {
	t.Parallel()

	accounts := stubAccounts{get: func(id int64) (account.Account, error) {
		if id != 1 {
			return account.Account{}, account.ErrNotFound
		}
		return account.Account{ID: 1, DocumentNumber: "12345678900"}, nil
	}}

	t.Run("found", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, deps{accounts: accounts}, http.MethodGet, "/accounts/1", "")
		assertResponse(t, rec, http.StatusOK, "application/json", `{"account_id": 1, "document_number": "12345678900"}`)
	})

	t.Run("not found", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, deps{accounts: accounts}, http.MethodGet, "/accounts/2", "")
		assertProblem(t, rec, http.StatusNotFound, "account not found")
	})

	for _, id := range []string{"abc", "0", "-1", "1.5", "+1", "01", "99999999999999999999"} {
		t.Run("invalid id "+id, func(t *testing.T) {
			t.Parallel()
			rec := serve(t, deps{}, http.MethodGet, "/accounts/"+id, "")
			assertProblem(t, rec, http.StatusBadRequest, "accountId must be a positive integer")
		})
	}
}

func TestCreateTransaction(t *testing.T) {
	t.Parallel()

	eventDate := time.Date(2020, 1, 5, 9, 34, 18, 589322000, time.UTC)
	var got transaction.CreateInput
	transactions := stubTransactions(func(in transaction.CreateInput) (transaction.Transaction, error) {
		got = in
		return transaction.Transaction{
			ID: 4, AccountID: in.AccountID, OperationType: in.OperationType, Amount: -in.Amount, EventDate: eventDate,
		}, nil
	})

	rec := serve(t, deps{transactions: transactions}, http.MethodPost, "/transactions",
		`{"account_id": 1, "operation_type_id": 1, "amount": 123.45}`)

	assertResponse(t, rec, http.StatusCreated, "application/json", `{
		"transaction_id": 4,
		"account_id": 1,
		"operation_type_id": 1,
		"amount": -123.45,
		"event_date": "2020-01-05T09:34:18.589322Z"
	}`)
	want := transaction.CreateInput{AccountID: 1, OperationType: transaction.NormalPurchase, Amount: money.FromCents(12345)}
	if got != want {
		t.Errorf("service called with %+v, want %+v", got, want)
	}
}

func TestCreateTransactionErrors(t *testing.T) {
	t.Parallel()

	const valid = `{"account_id": 1, "operation_type_id": 4, "amount": 10}`
	tests := []struct {
		name       string
		body       string
		serviceErr error
		wantStatus int
		wantDetail string
	}{
		{"amount as string", `{"account_id": 1, "operation_type_id": 4, "amount": "10.00"}`, nil, 400,
			"amount: invalid amount: must be a JSON number, not a string"},
		{"amount too precise", `{"account_id": 1, "operation_type_id": 4, "amount": 1.234}`, nil, 400,
			`amount: invalid amount "1.234": at most 2 decimal places are allowed`},
		{"fractional account", `{"account_id": 1.5, "operation_type_id": 4, "amount": 10}`, nil, 400, "account_id must be an integer"},
		{"account as string", `{"account_id": "1", "operation_type_id": 4, "amount": 10}`, nil, 400, "account_id must be an integer"},
		{"invalid amount", valid, transaction.ErrInvalidAmount, 422, transaction.ErrInvalidAmount.Error()},
		{"invalid operation", valid, transaction.ErrInvalidOperationType, 422, transaction.ErrInvalidOperationType.Error()},
		{"invalid account id", valid, transaction.ErrInvalidAccountID, 422, transaction.ErrInvalidAccountID.Error()},
		{"account not found", valid, transaction.ErrAccountNotFound, 422, "account_id does not match an existing account"},
		{"unexpected", valid, errors.New("boom"), 500, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := deps{}
			if tt.serviceErr != nil {
				d.transactions = stubTransactions(func(transaction.CreateInput) (transaction.Transaction, error) {
					return transaction.Transaction{}, tt.serviceErr
				})
			}
			rec := serve(t, d, http.MethodPost, "/transactions", tt.body)
			assertProblem(t, rec, tt.wantStatus, tt.wantDetail)
		})
	}
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	rec := serve(t, deps{}, http.MethodGet, "/healthz", "")
	assertResponse(t, rec, http.StatusOK, "application/json", `{"status": "ok"}`)

	rec = serve(t, deps{health: stubHealth{err: errors.New("down")}}, http.MethodGet, "/healthz", "")
	assertProblem(t, rec, http.StatusServiceUnavailable, "database is unreachable")
}

func TestMethodNotAllowed(t *testing.T) {
	t.Parallel()

	rec := serve(t, deps{}, http.MethodDelete, "/accounts/1", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

func TestPanicRecovery(t *testing.T) {
	t.Parallel()

	accounts := stubAccounts{get: func(int64) (account.Account, error) { panic("bug") }}
	rec := serve(t, deps{accounts: accounts}, http.MethodGet, "/accounts/1", "")
	assertProblem(t, rec, http.StatusInternalServerError, "")
}

func TestRequestLogging(t *testing.T) {
	t.Parallel()

	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	accounts := stubAccounts{get: func(int64) (account.Account, error) { return account.Account{}, account.ErrNotFound }}
	h := httpapi.NewHandler(logger, accounts, unexpectedTransactions(t), stubHealth{})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/accounts/9", http.NoBody))

	var entry map[string]any
	if err := json.Unmarshal([]byte(logs.String()), &entry); err != nil {
		t.Fatalf("log line is not JSON: %v: %q", err, logs.String())
	}
	if entry["msg"] != "request" || entry["method"] != "GET" || entry["path"] != "/accounts/9" || entry["status"] != float64(404) {
		t.Errorf("log entry = %v", entry)
	}
	if _, ok := entry["duration_ms"].(float64); !ok {
		t.Errorf("log entry has no numeric duration_ms: %v", entry)
	}
}
