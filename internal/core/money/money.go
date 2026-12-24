// Package money handles NUMERIC(12,2) amounts as whole paise, so sums and
// comparisons are exact. In JSON an amount is a number with 2 decimals (§0.3).
package money

import (
	"fmt"
	"math/big"
	"strings"
)

// Amount is in paise (1/100 rupee).
type Amount int64

// Max is the largest value a NUMERIC(12,2) column holds.
const Max Amount = 999_999_999_999

var hundred = big.NewRat(100, 1)

// Parse reads "11999", "11999.5" or "11999.50". More than 2 decimals is an error.
func Parse(s string) (Amount, error) {
	s = strings.TrimSpace(s)
	// Length and exponent limits keep "1e999999999" from building a huge number.
	if s == "" || len(s) > 32 || strings.ContainsAny(s, "eE/_xX") {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	r.Mul(r, hundred)
	if !r.IsInt() || !r.Num().IsInt64() {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	return Amount(r.Num().Int64()), nil
}

// FromDB parses a value read from a NUMERIC column.
func FromDB(s string) Amount {
	a, err := Parse(s)
	if err != nil {
		panic("money: bad NUMERIC from database: " + s) // the column type rules this out
	}
	return a
}

func (a Amount) String() string {
	sign := ""
	if a < 0 {
		sign, a = "-", -a
	}
	return fmt.Sprintf("%s%d.%02d", sign, a/100, a%100)
}

// MarshalJSON writes a JSON number: 11999.00.
func (a Amount) MarshalJSON() ([]byte, error) { return []byte(a.String()), nil }

// SplitGST splits a tax-inclusive total into subtotal and tax.
func SplitGST(total Amount, percent int64) (subtotal, tax Amount) {
	d := 100 + percent
	subtotal = Amount((int64(total)*100 + d/2) / d)
	return subtotal, total - subtotal
}
