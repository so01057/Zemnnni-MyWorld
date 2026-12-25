package jv

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Trim is String.trim: it drops leading and trailing chars <= ' ' (not Unicode spaces).
func Trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// isJavaWhitespace is Character.isWhitespace.
func isJavaWhitespace(r rune) bool {
	switch r {
	case ' ', ' ', ' ':
		return false
	case '\t', '\n', '\u000B', '\f', '\r', '\u001C', '\u001D', '\u001E', '\u001F':
		return true
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// HasControl reports a control character in s: NUL, the other C0 and C1 codes, DEL, and bytes
// that are not UTF-8. Line breaks (LF, CR) pass when newlines is true. Postgres refuses NUL in
// text, and the rest has no place in a name or a path id.
func HasControl(s string, newlines bool) bool {
	for _, r := range s {
		if newlines && (r == '\n' || r == '\r') {
			continue
		}
		if unicode.IsControl(r) || r == utf8.RuneError {
			return true
		}
	}
	return false
}

// IsBlank is String.isBlank.
func IsBlank(s string) bool {
	for _, r := range s {
		if !isJavaWhitespace(r) {
			return false
		}
	}
	return true
}

// BlankOrNil reports p == null || p.isBlank().
func BlankOrNil(p *string) bool { return p == nil || IsBlank(*p) }

// Cap is s.length() > max ? s.substring(0, max) : s, counting UTF-16 units like Java.
func Cap(s string, max int) string {
	units := 0
	for i, r := range s {
		n := utf16.RuneLen(r)
		if n < 0 {
			n = 1
		}
		if units+n > max {
			return s[:i]
		}
		units += n
	}
	return s
}

// UTF16Len is String.length().
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if l := utf16.RuneLen(r); l > 0 {
			n += l
		} else {
			n++
		}
	}
	return n
}

// NumberText is toString() of the value Jackson gives a JSON number when it reads into a Map
// or a tree: Integer/Long/BigInteger print their digits, Double prints Double.toString.
func NumberText(n json.Number) string {
	s := string(n)
	if strings.ContainsAny(s, ".eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return s
		}
		return Double(f)
	}
	if i, ok := new(big.Int).SetString(s, 10); ok {
		return i.String()
	}
	return s
}

// Text is ExternalValues.text: null → "", otherwise toString().trim().
func Text(v any) string {
	if v == nil {
		return ""
	}
	return Trim(ToString(v))
}

// ToString is Object.toString of a value Jackson read into a Map.
func ToString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case json.Number:
		return NumberText(x)
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return Double(x)
	}
	return fmt.Sprint(v)
}

// ToLong is ExternalValues.toLong: commas removed, Long.parseLong, 0 when that fails.
func ToLong(v any) int64 {
	s := strings.ReplaceAll(Text(v), ",", "")
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// ToDecimal is ExternalValues.toBigDecimal: commas removed, new BigDecimal, ZERO when that fails.
func ToDecimal(v any) Decimal {
	s := strings.ReplaceAll(Text(v), ",", "")
	if s == "" {
		return Zero()
	}
	d, err := Parse(s)
	if err != nil {
		return Zero()
	}
	return d
}

// URLEncode is URLEncoder.encode(s, UTF_8): letters, digits and ".-*_" stay, space is "+".
func URLEncode(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '*', c == '_':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~'
}

func isSubDelim(c byte) bool { return strings.IndexByte("!$&'()*+,;=", c) >= 0 }

func isPchar(c byte) bool { return isUnreserved(c) || isSubDelim(c) || c == ':' || c == '@' }

func encodeWith(s string, allowed func(byte) bool) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if allowed(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// QueryParam encodes a query name or value the way Spring's UriComponentsBuilder template
// encoding does: only characters illegal in a query are escaped, so ':' and '+' stay as they are.
func QueryParam(s string) string {
	return encodeWith(s, func(c byte) bool { return c != '=' && c != '&' && (isPchar(c) || c == '/' || c == '?') })
}

// PathTemplate encodes a path the same way: '/' and pchars stay.
func PathTemplate(s string) string {
	return encodeWith(s, func(c byte) bool { return isPchar(c) || c == '/' })
}

// Query builds "a=1&b=2" in order with QueryParam encoding.
func Query(pairs ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(QueryParam(pairs[i]))
		b.WriteByte('=')
		b.WriteString(QueryParam(pairs[i+1]))
	}
	return b.String()
}

// LocalDateTime writes a TIMESTAMP the way Jackson writes java.time.LocalDateTime:
// 2026-12-09T02:00:22.123456 (fraction trimmed, no zone).
type LocalDateTime time.Time

func (t LocalDateTime) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Time(t).Format("2006-01-02T15:04:05.999999999"))
}

// LocalTimePtr converts a nullable column value.
func LocalTimePtr(t *time.Time) *LocalDateTime {
	if t == nil {
		return nil
	}
	v := LocalDateTime(*t)
	return &v
}
