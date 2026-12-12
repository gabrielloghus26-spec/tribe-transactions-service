//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"transactions-routine/internal/postgres/postgrestest"
)

// TestEndToEnd drives the fully wired API over HTTP against a real database.
func TestEndToEnd(t *testing.T) {
	pool := postgrestest.NewPool(t)
	srv := httptest.NewServer(newHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), pool))
	t.Cleanup(srv.Close)

	call := func(method, path, body string, wantStatus int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()

		var got map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatalf("%s %s: decode response: %v", method, path, err)
		}
		if resp.StatusCode != wantStatus {
			t.Fatalf("%s %s: status %d, want %d: %v", method, path, resp.StatusCode, wantStatus, got)
		}
		return got
	}

	created := call(http.MethodPost, "/accounts", `{"document_number": "12345678900"}`, http.StatusCreated)
	if created["document_number"] != "12345678900" {
		t.Fatalf("created account = %v", created)
	}
	accountID := created["account_id"].(float64)

	fetched := call(http.MethodGet, fmt.Sprintf("/accounts/%.0f", accountID), "", http.StatusOK)
	if fetched["account_id"] != accountID || fetched["document_number"] != "12345678900" {
		t.Errorf("fetched account = %v, want %v", fetched, created)
	}

	call(http.MethodPost, "/accounts", `{"document_number": "12345678900"}`, http.StatusConflict)
	call(http.MethodGet, "/accounts/999", "", http.StatusNotFound)

	// The sign of the stored amount is derived from the operation type.
	for _, tt := range []struct {
		op     int
		amount string
		want   float64
	}{{1, "50.0", -50}, {2, "23.5", -23.5}, {3, "18.7", -18.7}, {4, "60.0", 60}} {
		op, want := tt.op, tt.want
		body := fmt.Sprintf(`{"account_id": %.0f, "operation_type_id": %d, "amount": %s}`, accountID, op, tt.amount)
		got := call(http.MethodPost, "/transactions", body, http.StatusCreated)
		if got["amount"] != want || got["operation_type_id"] != float64(op) || got["account_id"] != accountID {
			t.Errorf("operation %d: transaction = %v, want amount %v", op, got, want)
		}
		if _, err := time.Parse(time.RFC3339Nano, got["event_date"].(string)); err != nil {
			t.Errorf("operation %d: event_date %v is not RFC 3339: %v", op, got["event_date"], err)
		}
	}

	call(http.MethodPost, "/transactions", `{"account_id": 999, "operation_type_id": 1, "amount": 10}`, http.StatusUnprocessableEntity)
	call(http.MethodPost, "/transactions", `{"account_id": 1, "operation_type_id": 9, "amount": 10}`, http.StatusUnprocessableEntity)
	call(http.MethodGet, "/healthz", "", http.StatusOK)
}
