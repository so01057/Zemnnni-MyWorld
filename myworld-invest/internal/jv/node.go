package jv

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
)

// Decode reads JSON the way Jackson reads into Map/List: numbers keep their text (json.Number)
// so NumberText can print them as Java would.
func Decode(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// Node is a Jackson JsonNode over a decoded value. The zero Node is a MissingNode.
type Node struct {
	v       any
	present bool
}

// Tree is ObjectMapper.readTree.
func Tree(b []byte) (Node, error) {
	v, err := Decode(b)
	if err != nil {
		return Node{}, err
	}
	return Node{v: v, present: true}, nil
}

// Missing reports a MissingNode (a path that is not there). Java's get() returns null there.
func (n Node) Missing() bool { return !n.present }

// IsNull is JsonNode.isNull: an explicit JSON null.
func (n Node) IsNull() bool { return n.present && n.v == nil }

// NullOrMissing is the "v == null || v.isNull()" check after get().
func (n Node) NullOrMissing() bool { return !n.present || n.v == nil }

// IsNumber is JsonNode.isNumber.
func (n Node) IsNumber() bool {
	_, ok := n.v.(json.Number)
	return n.present && ok
}

// IsArray is JsonNode.isArray.
func (n Node) IsArray() bool {
	_, ok := n.v.([]any)
	return n.present && ok
}

// Path is JsonNode.path(field): a missing node unless n is an object with that field.
func (n Node) Path(field string) Node {
	m, ok := n.v.(map[string]any)
	if !n.present || !ok {
		return Node{}
	}
	v, ok := m[field]
	return Node{v: v, present: ok}
}

// Has is JsonNode.hasNonNull(field).
func (n Node) HasNonNull(field string) bool { return !n.Path(field).NullOrMissing() }

// Index is JsonNode.get(i)/path(i) on an array.
func (n Node) Index(i int) Node {
	a, ok := n.v.([]any)
	if !n.present || !ok || i < 0 || i >= len(a) {
		return Node{}
	}
	return Node{v: a[i], present: true}
}

// Len is JsonNode.size() for arrays.
func (n Node) Len() int {
	a, _ := n.v.([]any)
	return len(a)
}

// Elements iterates an array (forEach). Anything else has no elements.
func (n Node) Elements() []Node {
	a, _ := n.v.([]any)
	out := make([]Node, len(a))
	for i, v := range a {
		out[i] = Node{v: v, present: true}
	}
	return out
}

// Values is the field values of an object, in no particular order. Anything else has none.
func (n Node) Values() []Node {
	m, _ := n.v.(map[string]any)
	out := make([]Node, 0, len(m))
	for _, v := range m {
		out = append(out, Node{v: v, present: true})
	}
	return out
}

// AsText is JsonNode.asText(): text as is, numbers as Java prints them, containers and
// missing nodes as "", null as "null".
func (n Node) AsText() string {
	if !n.present {
		return ""
	}
	switch x := n.v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case json.Number:
		return NumberText(x)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// AsTextOr is JsonNode.asText(defaultValue): the default for missing nodes and nulls.
func (n Node) AsTextOr(def *string) *string {
	if n.NullOrMissing() {
		return def
	}
	s := n.AsText()
	return &s
}

// AsTextDefault is AsTextOr with a non-null default.
func (n Node) AsTextDefault(def string) string { return *n.AsTextOr(&def) }

// AsDouble is JsonNode.asDouble(defaultValue).
func (n Node) AsDouble(def float64) float64 {
	if !n.present {
		return def
	}
	switch x := n.v.(type) {
	case nil:
		return 0
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			return def
		}
		return f
	case string:
		s := Trim(x)
		if s == "" {
			return def
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return def
		}
		return f
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return def
}

// AsLong is JsonNode.asLong(defaultValue).
func (n Node) AsLong(def int64) int64 {
	if !n.present {
		return def
	}
	switch x := n.v.(type) {
	case nil:
		return 0
	case json.Number:
		if i, err := strconv.ParseInt(string(x), 10, 64); err == nil {
			return i
		}
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			return def
		}
		return Long(f)
	case string:
		s := Trim(x)
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) {
			return def
		}
		return Long(f)
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return def
}
