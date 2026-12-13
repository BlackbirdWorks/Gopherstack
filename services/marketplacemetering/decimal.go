package marketplacemetering

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var decimalPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// Decimal is a non-negative usage quantity in canonical form: no leading integer zeros and no trailing fractional
// zeros, so 17, 17.0 and 17.00 are the same value. It is stored as a JSON string and reads back plain numbers
// written by earlier snapshots.
type Decimal string

// parseDecimal validates a QuantityAsDecimal-style string and returns its canonical form.
func parseDecimal(s string) (Decimal, bool) {
	if !decimalPattern.MatchString(s) {
		return "", false
	}

	whole, frac, _ := strings.Cut(s, ".")

	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}

	frac = strings.TrimRight(frac, "0")
	if frac == "" {
		return Decimal(whole), true
	}

	return Decimal(whole + "." + frac), true
}

func decimalOfInt(n int32) Decimal { return Decimal(strconv.FormatInt(int64(n), 10)) }

func (d Decimal) rat() *big.Rat {
	r, ok := new(big.Rat).SetString(string(d))
	if !ok {
		return new(big.Rat)
	}

	return r
}

// String returns the canonical text; an unset quantity is 0.
func (d Decimal) String() string {
	if d == "" {
		return "0"
	}

	return string(d)
}

// MarshalJSON writes the canonical text as a JSON string.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return []byte(`"` + d.String() + `"`), nil
}

// UnmarshalJSON reads a JSON string or a plain JSON number.
func (d *Decimal) UnmarshalJSON(raw []byte) error {
	c, ok := parseDecimal(strings.Trim(string(raw), `"`))
	if !ok {
		c = "0"
	}

	*d = c

	return nil
}
