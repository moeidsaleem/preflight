package ai

import "testing"

func TestParseMinorUnits(t *testing.T) {
	cases := []struct {
		in, cur string
		want    int64
		bad     bool
	}{
		{"12,450.00", "USD", 1245000, false},
		{"12.450,00", "USD", 1245000, false},
		{"12 450,5", "AED", 1245050, false},
		{"1'234'567.89", "ZAR", 123456789, false},
		{"14,250,000.00", "CDF", 1425000000, false},
		{"9450000", "TZS", 945000000, false},
		{"USD 4,860.00", "USD", 486000, false},
		{"$4860", "USD", 486000, false},
		{"1,234", "USD", 123400, false}, // thousands mark, not decimal
		{"12.5", "USD", 1250, false},
		{"1234.567", "USD", 0, true}, // sub-minor precision lost
		{"1234.500", "USD", 123450, false},
		{"5,000", "JPY", 5000, false},
		{"1.234", "KWD", 1234, false},
		{"(500.00)", "USD", -50000, false},
		{"", "USD", 0, true},
		{"abc", "USD", 0, true},
		{"12/50", "USD", 0, true},
		{"1.2.3.4,5", "USD", 0, true},
		{"10", "XXX", 0, true},
		{"99999999999999999.00", "USD", 0, true},
	}
	for _, c := range cases {
		got, err := ParseMinorUnits(c.in, c.cur)
		if c.bad {
			if err == nil {
				t.Errorf("%q %s: want error, got %d", c.in, c.cur, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%q %s: got %d, %v; want %d", c.in, c.cur, got, err, c.want)
		}
	}
}

func TestFormatMinorRoundTrip(t *testing.T) {
	for _, c := range []struct {
		m   int64
		cur string
		s   string
	}{{1245000, "USD", "12450.00"}, {5, "USD", "0.05"}, {5000, "JPY", "5000"}, {-1234, "KWD", "-1.234"}} {
		if got := FormatMinor(c.m, c.cur); got != c.s {
			t.Errorf("FormatMinor(%d,%s)=%s want %s", c.m, c.cur, got, c.s)
		}
	}
	for _, v := range []int64{0, 1, 99, 100, 123456789, 1 << 40} {
		s := FormatMinor(v, "USD")
		back, err := ParseMinorUnits(s, "USD")
		if err != nil || back != v {
			t.Errorf("round trip %d -> %s -> %d (%v)", v, s, back, err)
		}
	}
}
