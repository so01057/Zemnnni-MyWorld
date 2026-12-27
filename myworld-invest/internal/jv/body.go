package jv

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Body is a request body read with Jackson's default leniency (Spring Boot's ObjectMapper):
// unknown fields are ignored, a missing or null field leaves the Java default, and scalars
// are coerced ("5" into a decimal, 5 into a String, "true" into a boolean). A value that cannot
// be coerced is an error, which Spring answers with 400.
type Body map[string]any

// ErrBody is HttpMessageNotReadableException.
var ErrBody = errors.New("jv: unreadable body")

// ReadBody decodes an object body. An empty body, "null" or a non-object is ErrBody.
func ReadBody(b []byte) (Body, error) {
	v, err := Decode(b)
	if err != nil {
		return nil, ErrBody
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, ErrBody
	}
	return Body(m), nil
}

// Str reads a String field: nil when absent or null.
func (b Body) Str(key string) (*string, error) {
	switch x := b[key].(type) {
	case nil:
		return nil, nil
	case string:
		return &x, nil
	case json.Number:
		s := string(x)
		/* Jackson keeps the number's own text for a String target */
		return &s, nil
	case bool:
		s := strconv.FormatBool(x)
		return &s, nil
	}
	return nil, ErrBody
}

// Bool reads a primitive boolean: false when absent or null.
func (b Body) Bool(key string) (bool, error) {
	switch x := b[key].(type) {
	case nil:
		return false, nil
	case bool:
		return x, nil
	case string:
		switch strings.TrimSpace(x) {
		case "true", "True", "TRUE":
			return true, nil
		case "false", "False", "FALSE", "":
			return false, nil
		}
	case json.Number:
		if i, err := strconv.ParseInt(string(x), 10, 64); err == nil {
			return i != 0, nil
		}
	}
	return false, ErrBody
}

// Decimal reads a BigDecimal: nil when absent or null, the exact number text otherwise.
func (b Body) Decimal(key string) (*Decimal, error) {
	var s string
	switch x := b[key].(type) {
	case nil:
		return nil, nil
	case json.Number:
		s = string(x)
	case string:
		s = strings.TrimSpace(x)
		if s == "" {
			return nil, nil
		}
	default:
		return nil, ErrBody
	}
	d, err := Parse(s)
	if err != nil {
		return nil, ErrBody
	}
	return &d, nil
}
