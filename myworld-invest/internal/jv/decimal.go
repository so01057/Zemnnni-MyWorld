// Package jv reproduces the few Java library behaviours the invest API exposes in its JSON:
// java.math.BigDecimal arithmetic and toString, Double.toString, String.format("%.2f"),
// String.trim/isBlank, URLEncoder and Spring's query encoding. The Java service computed money
// with BigDecimal and Jackson wrote it with toString, so "1380.50" and "1.0E+7" must come out
// byte for byte the same.
package jv

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
)

// Decimal is java.math.BigDecimal: unscaled × 10^-scale. The zero value is 0 with scale 0.
type Decimal struct {
	u     *big.Int
	scale int32
}

var (
	bigTen = big.NewInt(10)
	// Hundred is BigDecimal.valueOf(100).
	Hundred = FromInt(100)
)

// Zero is BigDecimal.ZERO.
func Zero() Decimal { return Decimal{} }

// FromInt is BigDecimal.valueOf(long).
func FromInt(n int64) Decimal { return Decimal{u: big.NewInt(n)} }

func (d Decimal) unscaled() *big.Int {
	if d.u == nil {
		return new(big.Int)
	}
	return d.u
}

// Scale is BigDecimal.scale().
func (d Decimal) Scale() int32 { return d.scale }

var errFormat = errors.New("jv: not a BigDecimal")

// Parse is new BigDecimal(String): optional sign, digits with an optional point, optional
// exponent. Anything else is an error, as NumberFormatException is in Java.
func Parse(s string) (Decimal, error) {
	if s == "" {
		return Decimal{}, errFormat
	}
	i := 0
	neg := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		i++
	}
	var digits strings.Builder
	scale := int64(0)
	seenPoint, seenDigit := false, false
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits.WriteByte(c)
			seenDigit = true
			if seenPoint {
				scale++
			}
		case c == '.' && !seenPoint:
			seenPoint = true
		case c == 'e' || c == 'E':
			goto exponent
		default:
			return Decimal{}, errFormat
		}
	}
	return build(digits.String(), neg, scale, seenDigit)
exponent:
	{
		if !seenDigit {
			return Decimal{}, errFormat
		}
		exp, err := strconv.ParseInt(s[i+1:], 10, 32)
		if err != nil || len(s[i+1:]) == 0 {
			return Decimal{}, errFormat
		}
		return build(digits.String(), neg, scale-exp, true)
	}
}

func build(digits string, neg bool, scale int64, ok bool) (Decimal, error) {
	if !ok || scale > 1<<31-1 || scale < -(1<<31) {
		return Decimal{}, errFormat
	}
	u, good := new(big.Int).SetString(digits, 10)
	if !good {
		return Decimal{}, errFormat
	}
	if neg {
		u.Neg(u)
	}
	return Decimal{u: u, scale: int32(scale)}, nil
}

// FromDouble is BigDecimal.valueOf(double): the decimal Double.toString prints.
func FromDouble(f float64) (Decimal, error) {
	return Parse(Double(f))
}

func pow10(n int64) *big.Int {
	return new(big.Int).Exp(bigTen, big.NewInt(n), nil)
}

// align returns both unscaled values at the larger scale.
func align(a, b Decimal) (*big.Int, *big.Int, int32) {
	au, bu := new(big.Int).Set(a.unscaled()), new(big.Int).Set(b.unscaled())
	switch {
	case a.scale > b.scale:
		bu.Mul(bu, pow10(int64(a.scale-b.scale)))
		return au, bu, a.scale
	case b.scale > a.scale:
		au.Mul(au, pow10(int64(b.scale-a.scale)))
		return au, bu, b.scale
	}
	return au, bu, a.scale
}

// Add is BigDecimal.add: the result has the larger scale.
func (d Decimal) Add(o Decimal) Decimal {
	a, b, s := align(d, o)
	return Decimal{u: a.Add(a, b), scale: s}
}

// Sub is BigDecimal.subtract.
func (d Decimal) Sub(o Decimal) Decimal {
	a, b, s := align(d, o)
	return Decimal{u: a.Sub(a, b), scale: s}
}

// Mul is BigDecimal.multiply: the scales add up.
func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{u: new(big.Int).Mul(d.unscaled(), o.unscaled()), scale: d.scale + o.scale}
}

// Cmp is BigDecimal.compareTo: numeric, so 2.0 equals 2.00.
func (d Decimal) Cmp(o Decimal) int {
	a, b, _ := align(d, o)
	return a.Cmp(b)
}

// Sign is BigDecimal.signum.
func (d Decimal) Sign() int { return d.unscaled().Sign() }

// IsZero reports compareTo(ZERO) == 0.
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// quoHalfUp divides num by den rounding half away from zero (RoundingMode.HALF_UP).
func quoHalfUp(num, den *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if r.Sign() == 0 {
		return q
	}
	twice := new(big.Int).Abs(r)
	twice.Lsh(twice, 1)
	if twice.Cmp(new(big.Int).Abs(den)) >= 0 {
		if num.Sign()*den.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}

// ErrDivideByZero is Java's ArithmeticException("/ by zero").
var ErrDivideByZero = errors.New("jv: division by zero")

// Div is BigDecimal.divide(o, scale, RoundingMode.HALF_UP).
func (d Decimal) Div(o Decimal, scale int32) (Decimal, error) {
	if o.Sign() == 0 {
		return Decimal{}, ErrDivideByZero
	}
	e := int64(scale) - int64(d.scale) + int64(o.scale)
	num, den := new(big.Int).Set(d.unscaled()), new(big.Int).Set(o.unscaled())
	if e >= 0 {
		num.Mul(num, pow10(e))
	} else {
		den.Mul(den, pow10(-e))
	}
	return Decimal{u: quoHalfUp(num, den), scale: scale}, nil
}

// MustDiv is Div for callers that already checked the divisor.
func (d Decimal) MustDiv(o Decimal, scale int32) Decimal {
	q, err := d.Div(o, scale)
	if err != nil {
		panic(err)
	}
	return q
}

// SetScale is BigDecimal.setScale(scale, RoundingMode.HALF_UP).
func (d Decimal) SetScale(scale int32) Decimal {
	if scale >= d.scale {
		return Decimal{u: new(big.Int).Mul(d.unscaled(), pow10(int64(scale-d.scale))), scale: scale}
	}
	return Decimal{u: quoHalfUp(new(big.Int).Set(d.unscaled()), pow10(int64(d.scale-scale))), scale: scale}
}

// Trimmed is the same number without the zeros at the end of its fraction, and with a scale of
// at least 0: 1.000 is 1, 0.2500 is 0.25, 1E+2 is 100. A count that came as "3.0" prints as 3.
func (d Decimal) Trimmed() Decimal {
	if d.scale < 0 {
		return d.SetScale(0)
	}
	u, scale := new(big.Int).Set(d.unscaled()), d.scale
	for q, r := new(big.Int), new(big.Int); scale > 0; scale-- {
		if q.QuoRem(u, bigTen, r); r.Sign() != 0 {
			break
		}
		u.Set(q)
	}
	return Decimal{u: u, scale: scale}
}

// Float64 is BigDecimal.doubleValue (correctly rounded).
func (d Decimal) Float64() float64 {
	f, _ := strconv.ParseFloat(d.String(), 64)
	return f
}

// Int64 is BigDecimal.longValue: the fraction is dropped and only the low 64 bits are kept.
func (d Decimal) Int64() int64 {
	u := new(big.Int).Set(d.unscaled())
	if d.scale > 0 {
		u.Quo(u, pow10(int64(d.scale)))
	} else if d.scale < 0 {
		u.Mul(u, pow10(int64(-d.scale)))
	}
	if u.IsInt64() {
		return u.Int64()
	}
	mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 64), big.NewInt(1))
	low := new(big.Int).And(u, mask).Uint64()
	return int64(low)
}

// String is BigDecimal.toString: plain unless the scale is negative or the number is tiny,
// then scientific with "E+n"/"E-n". Jackson writes BigDecimal with this.
func (d Decimal) String() string {
	u := d.unscaled()
	coeff := new(big.Int).Abs(u).String()
	neg := u.Sign() < 0
	adjusted := -int64(d.scale) + int64(len(coeff)-1)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	if d.scale >= 0 && adjusted >= -6 {
		writePlain(&b, coeff, int(d.scale))
		return b.String()
	}
	b.WriteString(coeff[:1])
	if len(coeff) > 1 {
		b.WriteByte('.')
		b.WriteString(coeff[1:])
	}
	b.WriteByte('E')
	if adjusted > 0 {
		b.WriteByte('+')
	}
	b.WriteString(strconv.FormatInt(adjusted, 10))
	return b.String()
}

// PlainString is BigDecimal.toPlainString.
func (d Decimal) PlainString() string {
	u := d.unscaled()
	var b strings.Builder
	if u.Sign() < 0 {
		b.WriteByte('-')
	}
	coeff := new(big.Int).Abs(u).String()
	if d.scale < 0 {
		if u.Sign() == 0 {
			return "0"
		}
		b.WriteString(coeff)
		b.WriteString(strings.Repeat("0", int(-d.scale)))
		return b.String()
	}
	writePlain(&b, coeff, int(d.scale))
	return b.String()
}

func writePlain(b *strings.Builder, coeff string, scale int) {
	switch {
	case scale == 0:
		b.WriteString(coeff)
	case len(coeff) > scale:
		b.WriteString(coeff[:len(coeff)-scale])
		b.WriteByte('.')
		b.WriteString(coeff[len(coeff)-scale:])
	default:
		b.WriteString("0.")
		b.WriteString(strings.Repeat("0", scale-len(coeff)))
		b.WriteString(coeff)
	}
}

// MarshalJSON writes the number the way Jackson writes a BigDecimal (toString, unquoted).
func (d Decimal) MarshalJSON() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalJSON reads a JSON number or numeric string exactly, as Jackson does for BigDecimal.
func (d *Decimal) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' {
		uq, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		s = strings.TrimSpace(uq)
	}
	v, err := Parse(s)
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// Ptr returns a pointer to d, for nullable BigDecimal fields.
func (d Decimal) Ptr() *Decimal { return &d }

// OrZero is the null-safe value: a nil pointer reads as ZERO.
func OrZero(p *Decimal) Decimal {
	if p == nil {
		return Zero()
	}
	return *p
}
