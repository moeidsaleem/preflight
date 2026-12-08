// Package money holds amounts as integer minor units with an ISO 4217 currency. Never floats.
package money

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strings"
)

var (
	ErrCurrency  = errors.New("money: invalid or mismatched currency")
	ErrOverflow  = errors.New("money: overflow")
	ErrNegative  = errors.New("money: negative amount")
	ErrBadRate   = errors.New("money: invalid exchange rate")
	currencyForm = regexp.MustCompile(`^[A-Z]{3}$`)
)

type Money struct {
	Amount   int64  `json:"amount_minor"`
	Currency string `json:"currency"`
}

// exponent is the number of minor-unit digits. Default 2.
var exponent = map[string]int{
	"JPY": 0, "KRW": 0, "UGX": 0, "RWF": 0, "XAF": 0, "XOF": 0, "VND": 0, "CLP": 0,
	"KWD": 3, "BHD": 3, "OMR": 3, "JOD": 3, "TND": 3,
}

func Exponent(currency string) int {
	if e, ok := exponent[currency]; ok {
		return e
	}
	return 2
}

func ValidCurrency(c string) bool { return currencyForm.MatchString(c) }

func New(amount int64, currency string) (Money, error) {
	if !ValidCurrency(currency) {
		return Money{}, fmt.Errorf("%w: %q", ErrCurrency, currency)
	}
	return Money{Amount: amount, Currency: currency}, nil
}

func USD(minor int64) Money { return Money{Amount: minor, Currency: "USD"} }

func (m Money) IsZero() bool { return m.Amount == 0 }

func (m Money) Add(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrency, m.Currency, o.Currency)
	}
	if (o.Amount > 0 && m.Amount > math.MaxInt64-o.Amount) || (o.Amount < 0 && m.Amount < math.MinInt64-o.Amount) {
		return Money{}, ErrOverflow
	}
	return Money{Amount: m.Amount + o.Amount, Currency: m.Currency}, nil
}

func (m Money) Sub(o Money) (Money, error) {
	if o.Amount == math.MinInt64 {
		return Money{}, ErrOverflow
	}
	return m.Add(Money{Amount: -o.Amount, Currency: o.Currency})
}

// Mul multiplies by a whole number (term in months).
func (m Money) Mul(n int64) (Money, error) {
	if n == 0 || m.Amount == 0 {
		return Money{Amount: 0, Currency: m.Currency}, nil
	}
	p := new(big.Int).Mul(big.NewInt(m.Amount), big.NewInt(n))
	if !p.IsInt64() {
		return Money{}, ErrOverflow
	}
	return Money{Amount: p.Int64(), Currency: m.Currency}, nil
}

func (m Money) Cmp(o Money) (int, error) {
	if m.Currency != o.Currency {
		return 0, ErrCurrency
	}
	switch {
	case m.Amount < o.Amount:
		return -1, nil
	case m.Amount > o.Amount:
		return 1, nil
	}
	return 0, nil
}

func (m Money) String() string { return Format(m) }

// Format renders "USD 12,000.00" using the currency's minor-unit exponent.
func Format(m Money) string {
	e := Exponent(m.Currency)
	neg := m.Amount < 0
	abs := new(big.Int).Abs(big.NewInt(m.Amount))
	div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(e)), nil)
	q, r := new(big.Int).QuoRem(abs, div, new(big.Int))
	whole := groupThousands(q.String())
	out := whole
	if e > 0 {
		out = fmt.Sprintf("%s.%0*s", whole, e, r.String())
	}
	if neg {
		out = "-" + out
	}
	return m.Currency + " " + out
}

// FormatWhole renders without minor units, e.g. "USD 84,200", for sentences.
func FormatWhole(m Money) string {
	e := Exponent(m.Currency)
	div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(e)), nil)
	q := new(big.Int).Quo(big.NewInt(m.Amount), div)
	return m.Currency + " " + groupThousands(q.String())
}

func groupThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Rate is USD per one whole unit of a currency, held exactly as a rational.
type Rate struct{ r *big.Rat }

func ParseRate(s string) (Rate, error) {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(s))
	if !ok || r.Sign() <= 0 {
		return Rate{}, fmt.Errorf("%w: %q", ErrBadRate, s)
	}
	return Rate{r: r}, nil
}

func MustRate(s string) Rate {
	r, err := ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func (r Rate) String() string {
	if r.r == nil {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(r.r.FloatString(12), "0"), ".")
}

// Decimal returns a fixed 10-place string that fits numeric(20,10) in Postgres.
func (r Rate) Decimal() string {
	if r.r == nil {
		return "0"
	}
	return r.r.FloatString(10)
}

// ToUSD converts to USD minor units, rounding half away from zero.
// usd_minor = amount_minor / 10^exp(from) * rate * 10^2.
func (r Rate) ToUSD(m Money) (Money, error) {
	if r.r == nil || r.r.Sign() <= 0 {
		return Money{}, ErrBadRate
	}
	if m.Currency == "USD" {
		return m, nil
	}
	num := new(big.Rat).SetInt64(m.Amount)
	num.Mul(num, r.r)
	num.Mul(num, big.NewRat(100, 1))
	num.Quo(num, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(Exponent(m.Currency))), nil)))
	v := roundHalfAway(num)
	if !v.IsInt64() {
		return Money{}, ErrOverflow
	}
	return Money{Amount: v.Int64(), Currency: "USD"}, nil
}

func roundHalfAway(x *big.Rat) *big.Int {
	n := new(big.Int).Set(x.Num())
	d := x.Denom()
	neg := n.Sign() < 0
	n.Abs(n)
	q, rem := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q
}

// Allocate splits an amount by integer weights with no loss: the parts always sum to the whole.
func Allocate(m Money, weights []int64) ([]Money, error) {
	var total int64
	for _, w := range weights {
		if w < 0 {
			return nil, ErrNegative
		}
		total += w
	}
	if total == 0 {
		return nil, errors.New("money: zero weights")
	}
	out := make([]Money, len(weights))
	var assigned int64
	for i, w := range weights {
		p := new(big.Int).Mul(big.NewInt(m.Amount), big.NewInt(w))
		p.Quo(p, big.NewInt(total))
		out[i] = Money{Amount: p.Int64(), Currency: m.Currency}
		assigned += out[i].Amount
	}
	rest := m.Amount - assigned
	for i := 0; rest != 0; i = (i + 1) % len(out) {
		if rest > 0 {
			out[i].Amount++
			rest--
		} else {
			out[i].Amount--
			rest++
		}
	}
	return out, nil
}

// BasisPointsChange returns (to-from)/from in basis points, rounded half away from zero. from must be > 0.
func BasisPointsChange(from, to int64) int64 {
	if from <= 0 {
		return 0
	}
	num := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(to-from), big.NewInt(10000)), big.NewInt(from))
	return roundHalfAway(num).Int64()
}
