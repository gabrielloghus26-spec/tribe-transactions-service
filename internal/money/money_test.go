package money_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"transactions-routine/internal/money"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want money.Amount
	}{
		{"0", 0},
		{"-0", 0},
		{"0.01", 1},
		{"1", 100},
		{"1.5", 150},
		{"123.45", 12345},
		{"-50", -5000},
		{"-0.5", -50},
		{"1.500", 150}, // trailing zeros beyond the scale are exact
		{"007.10", 710},
		{"92233720368547758.07", math.MaxInt64},
		{"-92233720368547758.08", math.MinInt64},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := money.Parse(tt.in)
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("Parse(%q) = %d cents, want %d", tt.in, got.Cents(), tt.want.Cents())
			}
		})
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	for _, in := range []string{
		"", "-", ".", "1.", ".5", "-.5", "--1", "+1", " 1", "1 ", "1,50", "1.2.3",
		"abc", "1e2", "0x10", "NaN", "Infinity", "١٢٣", // non-ASCII digits
		"1.234",                 // more than two decimal places
		"92233720368547758.08",  // overflows int64 cents
		"-92233720368547758.09", // underflows int64 cents
	} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()
			if got, err := money.Parse(in); !errors.Is(err, money.ErrInvalidAmount) {
				t.Errorf("Parse(%q) = (%v, %v), want ErrInvalidAmount", in, got, err)
			}
		})
	}
}

func TestString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   money.Amount
		want string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{-5, "-0.05"},
		{12345, "123.45"},
		{-5000, "-50.00"},
		{math.MaxInt64, "92233720368547758.07"},
		{math.MinInt64, "-92233720368547758.08"},
	}
	for _, tt := range tests {
		if got := tt.in.String(); got != tt.want {
			t.Errorf("Amount(%d).String() = %q, want %q", tt.in.Cents(), got, tt.want)
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	t.Parallel()

	type payload struct {
		Amount money.Amount `json:"amount"`
	}
	for _, cents := range []int64{0, 1, -1, 12345, -5000, math.MaxInt64, math.MinInt64} {
		in := payload{Amount: money.FromCents(cents)}
		data, err := json.Marshal(in)
		if err != nil {
			t.Fatalf("Marshal(%d) error = %v", cents, err)
		}
		var out payload
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("Unmarshal(%s) error = %v", data, err)
		}
		if out != in {
			t.Errorf("round trip of %d cents via %s = %d cents", cents, data, out.Amount.Cents())
		}
	}
}

func TestMarshalJSON(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal(map[string]money.Amount{"amount": money.FromCents(-5000)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), `{"amount":-50.00}`; got != want {
		t.Errorf("Marshal = %s, want %s", got, want)
	}
}

func TestUnmarshalJSON(t *testing.T) {
	t.Parallel()

	t.Run("null leaves the value unchanged", func(t *testing.T) {
		t.Parallel()
		a := money.FromCents(42)
		if err := json.Unmarshal([]byte("null"), &a); err != nil {
			t.Fatalf("Unmarshal(null) error = %v", err)
		}
		if a != money.FromCents(42) {
			t.Errorf("Unmarshal(null) changed the value to %v", a)
		}
	})

	for _, in := range []string{`"12.50"`, `1.234`, `1e2`, `true`, `{}`, `[]`} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()
			var a money.Amount
			if err := json.Unmarshal([]byte(in), &a); !errors.Is(err, money.ErrInvalidAmount) {
				t.Errorf("Unmarshal(%s) error = %v, want ErrInvalidAmount", in, err)
			}
		})
	}
}
