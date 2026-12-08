package money_test

import (
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

func TestFormat(t *testing.T) {
	cases := map[string]money.Money{
		"USD 12,000.00":    {Amount: 1200000, Currency: "USD"},
		"CDF 0.05":         {Amount: 5, Currency: "CDF"},
		"JPY 1,234":        {Amount: 1234, Currency: "JPY"},
		"USD -1.50":        {Amount: -150, Currency: "USD"},
		"KWD 1.234":        {Amount: 1234, Currency: "KWD"},
		"USD 1,234,567.89": {Amount: 123456789, Currency: "USD"},
	}
	for want, m := range cases {
		if got := money.Format(m); got != want {
			t.Errorf("Format(%v) = %q, want %q", m, got, want)
		}
	}
	if got := money.FormatWhole(money.USD(8420099)); got != "USD 84,200" {
		t.Errorf("FormatWhole = %q", got)
	}
}

func TestToUSD_SeedRates(t *testing.T) {
	// Leila raises an IT request in Congolese francs: CDF 20,000,000.00 at 0.00035 USD/unit = USD 7,000.00
	cdf := money.Money{Amount: 2_000_000_000, Currency: "CDF"}
	got, err := money.MustRate("0.00035").ToUSD(cdf)
	if err != nil || got != money.USD(700_000) {
		t.Fatalf("got %v %v", got, err)
	}
	// AED 36,700.00 at 0.2723 = USD 9,993.41
	aed := money.Money{Amount: 3_670_000, Currency: "AED"}
	got, _ = money.MustRate("0.2723").ToUSD(aed)
	if got.Amount != 999_341 {
		t.Fatalf("AED got %v", got)
	}
	// USD passes through untouched even with a rate supplied.
	if g, _ := money.MustRate("1").ToUSD(money.USD(5)); g != money.USD(5) {
		t.Fatal(g)
	}
}

func TestRateRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "abc", "0", "-1", "1/0"} {
		if _, err := money.ParseRate(s); err == nil {
			t.Errorf("ParseRate(%q) should fail", s)
		}
	}
}

func TestAddCurrencyMismatchAndOverflow(t *testing.T) {
	if _, err := money.USD(1).Add(money.Money{Amount: 1, Currency: "AED"}); err == nil {
		t.Fatal("mixed currencies must fail")
	}
	if _, err := money.USD(math.MaxInt64).Add(money.USD(1)); err != money.ErrOverflow {
		t.Fatalf("want overflow, got %v", err)
	}
	if _, err := money.USD(math.MaxInt64).Mul(2); err != money.ErrOverflow {
		t.Fatalf("want overflow, got %v", err)
	}
}

func TestBasisPointsChange(t *testing.T) {
	cases := []struct{ from, to, want int64 }{
		{500000, 525000, 500}, // +5%
		{500000, 800000, 6000},
		{500000, 450000, -1000},
		{500000, 500000, 0},
		{3, 4, 3333},
	}
	for _, c := range cases {
		if got := money.BasisPointsChange(c.from, c.to); got != c.want {
			t.Errorf("bps(%d,%d)=%d want %d", c.from, c.to, got, c.want)
		}
	}
}

func genMoney(t *rapid.T) money.Money {
	return money.Money{Amount: rapid.Int64Range(-1e12, 1e12).Draw(t, "amount"), Currency: rapid.SampledFrom([]string{"USD", "AED", "CDF", "TZS", "KES", "ZAR"}).Draw(t, "cur")}
}

func TestProp_AddCommutativeAssociative(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cur := "USD"
		a := money.Money{Amount: rapid.Int64Range(-1e12, 1e12).Draw(t, "a"), Currency: cur}
		b := money.Money{Amount: rapid.Int64Range(-1e12, 1e12).Draw(t, "b"), Currency: cur}
		c := money.Money{Amount: rapid.Int64Range(-1e12, 1e12).Draw(t, "c"), Currency: cur}
		ab, _ := a.Add(b)
		ba, _ := b.Add(a)
		if ab != ba {
			t.Fatalf("not commutative %v %v", ab, ba)
		}
		l1, _ := ab.Add(c)
		bc, _ := b.Add(c)
		l2, _ := a.Add(bc)
		if l1 != l2 {
			t.Fatalf("not associative")
		}
		z, _ := a.Sub(a)
		if !z.IsZero() {
			t.Fatalf("a-a != 0")
		}
	})
}

func TestProp_AllocateConservesTotal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		m := genMoney(t)
		n := rapid.IntRange(1, 8).Draw(t, "n")
		w := make([]int64, n)
		var any bool
		for i := range w {
			w[i] = rapid.Int64Range(0, 1000).Draw(t, "w")
			if w[i] > 0 {
				any = true
			}
		}
		if !any {
			w[0] = 1
		}
		parts, err := money.Allocate(m, w)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, p := range parts {
			sum += p.Amount
		}
		if sum != m.Amount {
			t.Fatalf("parts sum %d != %d", sum, m.Amount)
		}
	})
}

func TestProp_ToUSD(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		amt := rapid.Int64Range(0, 1e13).Draw(t, "amt")
		cur := rapid.SampledFrom([]string{"AED", "CDF", "TZS", "KES", "ZAR"}).Draw(t, "cur")
		rate := money.MustRate(rapid.SampledFrom([]string{"0.2723", "0.00035", "0.00039", "0.00775", "0.0560"}).Draw(t, "rate"))
		m := money.Money{Amount: amt, Currency: cur}
		usd, err := rate.ToUSD(m)
		if err != nil {
			t.Fatal(err)
		}
		if usd.Currency != "USD" || usd.Amount < 0 {
			t.Fatalf("bad %v", usd)
		}
		// monotonic: more local currency never yields less USD
		more, _ := rate.ToUSD(money.Money{Amount: amt + 1000, Currency: cur})
		if more.Amount < usd.Amount {
			t.Fatalf("not monotonic")
		}
		// doubling the amount doubles the USD within one minor unit of rounding
		dbl, _ := rate.ToUSD(money.Money{Amount: amt * 2, Currency: cur})
		if d := dbl.Amount - 2*usd.Amount; d < -1 || d > 1 {
			t.Fatalf("doubling drift %d", d)
		}
	})
}

func TestProp_MulMatchesRepeatedAdd(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := money.USD(rapid.Int64Range(0, 1e9).Draw(t, "a"))
		n := rapid.IntRange(1, 36).Draw(t, "n")
		sum := money.USD(0)
		for i := 0; i < n; i++ {
			sum, _ = sum.Add(a)
		}
		got, _ := a.Mul(int64(n))
		if got != sum {
			t.Fatalf("%v != %v", got, sum)
		}
	})
}
