package jv

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Double is Double.toString(f) on JDK 19+: the shortest decimal that reads back as f, but at
// least two significant digits, plain between 10^-3 and 10^7 and "d.dddE±n" outside it.
func Double(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	digits, exp := shortest(math.Abs(f))
	var b strings.Builder
	if f < 0 {
		b.WriteByte('-')
	}
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		/* value = 0.d1d2..dn × 10^(exp+1) */
		point := exp + 1
		switch {
		case point <= 0:
			b.WriteString("0.")
			b.WriteString(strings.Repeat("0", -point))
			b.WriteString(digits)
		case point >= len(digits):
			b.WriteString(digits)
			b.WriteString(strings.Repeat("0", point-len(digits)))
			b.WriteString(".0")
		default:
			b.WriteString(digits[:point])
			b.WriteByte('.')
			b.WriteString(digits[point:])
		}
		return b.String()
	}
	b.WriteString(digits[:1])
	b.WriteByte('.')
	if len(digits) > 1 {
		b.WriteString(digits[1:])
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('E')
	b.WriteString(strconv.Itoa(exp))
	return b.String()
}

// shortest returns the significant digits (no trailing zeros beyond the second digit) and the
// decimal exponent of the first digit. Java never picks a one-digit result: when one digit is
// enough it takes the closest two-digit decimal (5e-324 prints as 4.9E-324).
func shortest(abs float64) (string, int) {
	s := strconv.FormatFloat(abs, 'e', -1, 64)
	mant, expPart, _ := strings.Cut(s, "e")
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == 1 {
		s = strconv.FormatFloat(abs, 'e', 1, 64)
		mant, expPart, _ = strings.Cut(s, "e")
		digits = strings.Replace(mant, ".", "", 1)
		digits = strings.TrimRight(digits, "0")
		if digits == "" {
			digits = "0"
		}
	}
	exp, _ := strconv.Atoi(expPart)
	return digits, exp
}

// JDouble is a Java double field: Jackson writes it with Double.toString (100.0, 1.0E7).
type JDouble float64

func (d JDouble) MarshalJSON() ([]byte, error) {
	f := float64(d)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		/* Jackson quotes non-numeric numbers by default */
		return json.Marshal(Double(f))
	}
	return []byte(Double(f)), nil
}

// Long is the Java (long) cast of a double: NaN is 0 and out-of-range values saturate.
func Long(f float64) int64 {
	switch {
	case math.IsNaN(f):
		return 0
	case f >= math.MaxInt64:
		return math.MaxInt64
	case f <= math.MinInt64:
		return math.MinInt64
	}
	return int64(f)
}

// Fixed is String.format("%.{prec}f", f), with "%,"-style grouping when group is set and a
// leading "+" for positive values when plus is set. Java rounds the shortest decimal of f half
// up (0.125 → "0.13", 1.005 → "1.01"), and a negative zero keeps its sign.
func Fixed(f float64, prec int32, group, plus bool) string {
	neg := math.Signbit(f) && !math.IsNaN(f)
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 0) {
		if neg {
			return "-Infinity"
		}
		if plus {
			return "+Infinity"
		}
		return "Infinity"
	}
	d, _ := Parse(Double(math.Abs(f)))
	s := d.SetScale(prec).PlainString()
	if group {
		intPart, frac, hasFrac := strings.Cut(s, ".")
		s = groupThousands(intPart)
		if hasFrac {
			s += "." + frac
		}
	}
	switch {
	case neg:
		return "-" + s
	case plus:
		return "+" + s
	}
	return s
}

func groupThousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	first := len(s) % 3
	if first > 0 {
		b.WriteString(s[:first])
	}
	for i := first; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
