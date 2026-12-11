// Package money holds monetary amounts as integer cents.
//
// Don't introduce float64 anywhere in the money path. 0.1+0.2 != 0.3 and
// rounding bugs in balances are miserable to track down after the fact.
package money

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Scale is the number of decimal places we keep. Only 2-decimal currencies
// are supported for now.
const Scale = 2

const centsPerUnit = 100

// ErrInvalidAmount is returned for input that can't be turned into an Amount.
var ErrInvalidAmount = errors.New("invalid amount")

// Amount is a value in cents. Zero value is 0.00.
type Amount int64

// FromCents builds an Amount from a cent count.
func FromCents(cents int64) Amount { return Amount(cents) }

// Cents returns the raw cent count.
func (a Amount) Cents() int64 { return int64(a) }

// Parse accepts plain decimals like "123.45", "-50" or "0.5".
//
// Intentionally strict: no exponents, no leading '+', no thousands
// separators, no whitespace. More than Scale decimals is an error, except
// trailing zeros ("1.500" is fine). We'd rather reject odd input than guess.
func Parse(s string) (Amount, error) {
	digits, negative := strings.CutPrefix(s, "-")
	intPart, fracPart, hasPoint := strings.Cut(digits, ".")
	if !isDigits(intPart) || (hasPoint && !isDigits(fracPart)) {
		return 0, fmt.Errorf("%w %q: must be a decimal number such as 123.45", ErrInvalidAmount, s)
	}

	fracPart = strings.TrimRight(fracPart, "0")
	if len(fracPart) > Scale {
		return 0, fmt.Errorf("%w %q: at most %d decimal places are allowed", ErrInvalidAmount, s, Scale)
	}
	fracPart += strings.Repeat("0", Scale-len(fracPart))

	if negative {
		intPart = "-" + intPart
	}
	cents, err := strconv.ParseInt(intPart+fracPart, 10, 64)
	if err != nil { // already checked it's all digits, so this can only be ErrRange
		return 0, fmt.Errorf("%w %q: out of range", ErrInvalidAmount, s)
	}
	return Amount(cents), nil
}

// String always prints two decimals, e.g. "-50.00".
func (a Amount) String() string {
	sign := ""
	// Do the negation in uint64, otherwise MinInt64 overflows.
	abs := uint64(a) //nolint:gosec // two's-complement reinterpretation is intended
	if a < 0 {
		sign = "-"
		abs = -abs
	}
	return fmt.Sprintf("%s%d.%02d", sign, abs/centsPerUnit, abs%centsPerUnit)
}

// MarshalJSON writes the amount as a bare JSON number (123.45), not a string.
func (a Amount) MarshalJSON() ([]byte, error) {
	return []byte(a.String()), nil
}

// UnmarshalJSON only takes JSON numbers. Accepting "10.00" as well would mean
// two wire formats to support forever. null is ignored, same as encoding/json
// does for other types.
func (a *Amount) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		return fmt.Errorf("%w: must be a JSON number, not a string", ErrInvalidAmount)
	}
	parsed, err := Parse(string(data))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
