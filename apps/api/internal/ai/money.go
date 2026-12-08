package ai

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var exponents = map[string]int{
	"USD": 2, "EUR": 2, "GBP": 2, "AED": 2, "SAR": 2, "ZAR": 2, "KES": 2, "TZS": 2, "CDF": 2,
	"CHF": 2, "CAD": 2, "AUD": 2, "INR": 2, "CNY": 2, "ZMW": 2, "UGX": 0, "RWF": 0, "JPY": 0,
	"KRW": 0, "XAF": 0, "XOF": 0, "KWD": 3, "BHD": 3, "OMR": 3,
}

// Exponent returns the number of minor-unit digits for a supported ISO currency.
func Exponent(currency string) (int, bool) {
	e, ok := exponents[strings.ToUpper(currency)]
	return e, ok
}

var ErrAmount = errors.New("ai: unreadable amount")

var currencyTok = regexp.MustCompile(`^\s*[A-Za-z]{3}\s*|\s*[A-Za-z]{3}\s*$|^\s*[$€£]\s*|\s*[$€£]\s*$`)

// ParseMinorUnits converts a decimal string such as "12,345.60", "12.345,60", "12 345,6" or
// "USD 4,860.00" into integer minor units for the currency, without floating point. Anything that
// is not clearly a plain decimal number is rejected.
func ParseMinorUnits(s, currency string) (int64, error) {
	exp, ok := Exponent(currency)
	if !ok {
		return 0, fmt.Errorf("%w: unknown currency %q", ErrAmount, currency)
	}
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg, s = true, strings.TrimSpace(s[1:len(s)-1])
	}
	if strings.HasPrefix(s, "-") {
		neg, s = true, strings.TrimSpace(s[1:])
	}
	for i := 0; i < 2; i++ {
		s = currencyTok.ReplaceAllString(s, "")
	}
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", "'", "").Replace(s)
	bad := func() (int64, error) { return 0, fmt.Errorf("%w: %q", ErrAmount, s) }
	if s == "" {
		return bad()
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r == '.' || r == ',') {
			return bad()
		}
	}
	intPart, fracPart, ok := splitDecimal(s, exp)
	if !ok {
		return bad()
	}
	if len(fracPart) > exp {
		if strings.Trim(fracPart[exp:], "0") != "" {
			return bad()
		}
		fracPart = fracPart[:exp]
	}
	fracPart += strings.Repeat("0", exp-len(fracPart))
	if intPart == "" || len(intPart) > 15 {
		return bad()
	}
	var n int64
	for _, r := range intPart + fracPart {
		n = n*10 + int64(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

// splitDecimal separates integer and fraction digits, validating thousands grouping.
func splitDecimal(v string, exp int) (intPart, frac string, ok bool) {
	last := strings.LastIndexAny(v, ".,")
	if last < 0 {
		return v, "", true
	}
	sep := v[last]
	other := byte('.')
	if sep == '.' {
		other = ','
	}
	head, tail := v[:last], v[last+1:]
	decimal := false
	switch {
	case strings.IndexByte(head, other) >= 0:
		decimal = true // 1.234,56 : last separator is the decimal mark
	case strings.IndexByte(head, sep) >= 0:
		decimal = false // 1,234,567 : repeated mark is thousands
	case len(tail) == 3 && len(head) <= 3 && len(head) > 0 && exp != 3 && head[0] != '0':
		decimal = false // 1,234 : thousands
	default:
		decimal = true
	}
	if decimal {
		if tail == "" || strings.ContainsAny(tail, ".,") {
			return "", "", false
		}
		ip, ok := groupedInt(head)
		return ip, tail, ok
	}
	ip, ok := groupedInt(v)
	return ip, "", ok
}

// groupedInt strips thousands marks after checking groups are 1-3 digits then exactly 3.
func groupedInt(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	if !strings.ContainsAny(s, ".,") {
		return s, true
	}
	var parts []string
	cur := ""
	var mark byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' || c == ',' {
			if mark != 0 && c != mark {
				return "", false
			}
			mark = c
			parts = append(parts, cur)
			cur = ""
			continue
		}
		cur += string(c)
	}
	parts = append(parts, cur)
	for i, p := range parts {
		if i == 0 && (len(p) < 1 || len(p) > 3) || i > 0 && len(p) != 3 {
			return "", false
		}
	}
	return strings.Join(parts, ""), true
}

// FormatMinor renders minor units for display and logs, for example 1234560 USD -> "12345.60".
func FormatMinor(minor int64, currency string) string {
	exp, _ := Exponent(currency)
	neg := minor < 0
	if neg {
		minor = -minor
	}
	s := fmt.Sprintf("%d", minor)
	if exp > 0 {
		for len(s) <= exp {
			s = "0" + s
		}
		s = s[:len(s)-exp] + "." + s[len(s)-exp:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
