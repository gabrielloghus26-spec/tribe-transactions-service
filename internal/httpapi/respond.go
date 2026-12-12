package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"transactions-routine/internal/account"
	"transactions-routine/internal/money"
	"transactions-routine/internal/transaction"
)

// Our payloads are a few dozen bytes, 64KB is plenty.
const maxBodyBytes = 64 << 10

// problem is the RFC 9457 error body.
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	writeBody(w, "application/json", status, body)
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	writeBody(w, "application/problem+json", status, problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	})
}

func writeBody(w http.ResponseWriter, contentType string, status int, body any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// Status is already sent, nothing useful to do with an error here.
	// Usually it just means the client hung up.
	_ = json.NewEncoder(w).Encode(body)
}

// writeError maps domain errors to status codes. Anything unexpected is
// logged and returned as a bare 500 so we don't leak internals.
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, account.ErrNotFound):
		writeProblem(w, http.StatusNotFound, account.ErrNotFound.Error())
	case errors.Is(err, account.ErrDuplicateDocumentNumber):
		writeProblem(w, http.StatusConflict, account.ErrDuplicateDocumentNumber.Error())
	case errors.Is(err, account.ErrInvalidDocumentNumber),
		errors.Is(err, transaction.ErrInvalidAccountID),
		errors.Is(err, transaction.ErrInvalidOperationType),
		errors.Is(err, transaction.ErrInvalidAmount):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, transaction.ErrAccountNotFound):
		writeProblem(w, http.StatusUnprocessableEntity, "account_id does not match an existing account")
	case errors.Is(err, context.Canceled):
		// Client went away. Not our bug, so log at info, not error.
		h.logger.InfoContext(r.Context(), "request canceled by client", "method", r.Method, "path", r.URL.Path)
		writeProblem(w, http.StatusInternalServerError, "")
	default:
		h.logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeProblem(w, http.StatusInternalServerError, "")
	}
}

// decodeJSON reads exactly one JSON object into dst. If it returns false the
// error response is already written, so the caller should just return.
//
// Unknown fields are rejected on purpose. Someone sending "documentNumber"
// instead of "document_number" should get an error, not an empty value.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()

	err := dec.Decode(dst)
	if err == nil {
		if trailing := dec.Decode(&struct{}{}); !errors.Is(trailing, io.EOF) {
			err = errors.Join(errTrailingData, trailing) // join, so a MaxBytesError still gets a 413
		}
	}
	if err == nil {
		return true
	}

	if maxBytesErr := (*http.MaxBytesError)(nil); errors.As(err, &maxBytesErr) {
		writeProblem(w, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("request body must not exceed %d bytes", maxBytesErr.Limit))
		return false
	}
	writeProblem(w, http.StatusBadRequest, describeDecodeError(err))
	return false
}

var errTrailingData = errors.New("request body must contain a single JSON object")

// describeDecodeError rewrites encoding/json errors into something we're OK
// showing clients (the raw ones mention Go types).
func describeDecodeError(err error) string {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
	)
	switch {
	case errors.Is(err, errTrailingData):
		return err.Error()
	case errors.Is(err, io.EOF):
		return "request body must not be empty"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "request body contains malformed JSON"
	case errors.As(err, &syntaxErr):
		return fmt.Sprintf("request body contains malformed JSON (at byte %d)", syntaxErr.Offset)
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return fmt.Sprintf("%s must be %s", typeErr.Field, describeKind(typeErr.Type.Kind()))
	case errors.As(err, &typeErr):
		return "request body must be a JSON object"
	case errors.Is(err, money.ErrInvalidAmount):
		return "amount: " + err.Error()
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		// No typed error for this in encoding/json, string matching is all we've got.
		return "request body contains " + strings.TrimPrefix(err.Error(), "json: ")
	default:
		return "request body is invalid"
	}
}

func describeKind(k reflect.Kind) string {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "an integer"
	case reflect.String:
		return "a string"
	default:
		return "a value of the documented type"
	}
}
