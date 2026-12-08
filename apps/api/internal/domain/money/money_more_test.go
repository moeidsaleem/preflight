package money_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

func TestNewValidatesCurrency(t *testing.T) {
	for _, c := range []string{"", "usd", "US", "USDX", "U$D"} {
		_, err := money.New(1, c)
		require.ErrorIs(t, err, money.ErrCurrency, c)
	}
	m, err := money.New(5, "KES")
	require.NoError(t, err)
	require.Equal(t, "KES 0.05", m.String())
}

func TestCompareSubAndZero(t *testing.T) {
	a, b := money.USD(500), money.USD(300)
	d, err := a.Sub(b)
	require.NoError(t, err)
	require.Equal(t, money.USD(200), d)
	c, err := a.Cmp(b)
	require.NoError(t, err)
	require.Equal(t, 1, c)
	c, _ = b.Cmp(a)
	require.Equal(t, -1, c)
	c, _ = a.Cmp(a)
	require.Equal(t, 0, c)
	_, err = a.Cmp(money.Money{Amount: 1, Currency: "AED"})
	require.ErrorIs(t, err, money.ErrCurrency)
	_, err = money.USD(math.MinInt64).Sub(money.USD(math.MinInt64))
	require.ErrorIs(t, err, money.ErrOverflow)
	require.True(t, money.USD(0).IsZero())
	z, _ := a.Mul(0)
	require.True(t, z.IsZero())
}

func TestRateStringsAndBounds(t *testing.T) {
	r := money.MustRate("0.00035")
	require.Equal(t, "0.00035", r.String())
	require.Equal(t, "0.0003500000", r.Decimal())
	var zero money.Rate
	require.Equal(t, "0", zero.String())
	require.Equal(t, "0", zero.Decimal())
	_, err := zero.ToUSD(money.Money{Amount: 1, Currency: "AED"})
	require.ErrorIs(t, err, money.ErrBadRate)
	_, err = money.MustRate("1000000000").ToUSD(money.Money{Amount: math.MaxInt64 / 2, Currency: "AED"})
	require.ErrorIs(t, err, money.ErrOverflow)
	require.Panics(t, func() { money.MustRate("nope") })
}

func TestAllocateRejectsBadWeights(t *testing.T) {
	_, err := money.Allocate(money.USD(100), []int64{1, -1})
	require.ErrorIs(t, err, money.ErrNegative)
	_, err = money.Allocate(money.USD(100), []int64{0, 0})
	require.Error(t, err)
	parts, err := money.Allocate(money.USD(-100), []int64{1, 1, 1})
	require.NoError(t, err)
	var sum int64
	for _, p := range parts {
		sum += p.Amount
	}
	require.EqualValues(t, -100, sum)
}

func TestFormatNegativeAndZeroExponent(t *testing.T) {
	require.Equal(t, "JPY -1,500", money.Format(money.Money{Amount: -1500, Currency: "JPY"}))
	require.Equal(t, "USD -12,000", money.FormatWhole(money.USD(-1200000)))
	require.Equal(t, 2, money.Exponent("CDF"))
	require.Equal(t, 0, money.Exponent("JPY"))
	require.Equal(t, 3, money.Exponent("KWD"))
}
