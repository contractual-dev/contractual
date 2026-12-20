// SPDX-License-Identifier: Apache-2.0

// Package core implements the shared structural differ for schema documents.
package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/contractual-dev/contractual/native/packages/types"
)

type undefinedValue struct{}

// Undefined represents a missing JSON member. A nil value represents JSON null.
var Undefined = undefinedValue{}

// Member is an object member in its authored position.
type Member struct {
	Key   string
	Value any
}

// Object retains member insertion order and enumerates keys in JavaScript
// Object.keys order (array-index keys first, followed by other insertion keys).
// The zero value is an empty object. Objects are mutable during construction.
type Object struct {
	keys   []string
	values map[string]any
}

// ResolvedSchema is an ordered JSON Schema object.
type ResolvedSchema = *Object

func NewObject(members ...Member) *Object {
	obj := &Object{}
	for _, member := range members {
		obj.Set(member.Key, member.Value)
	}
	return obj
}

func (o *Object) Set(key string, value any) {
	if o.values == nil {
		o.values = make(map[string]any)
	}
	if !o.Has(key) {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

func (o *Object) Lookup(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	value, ok := o.values[key]
	return value, ok
}

func (o *Object) Get(key string) any {
	if value, ok := o.Lookup(key); ok {
		return value
	}
	return Undefined
}

func (o *Object) Has(key string) bool {
	_, ok := o.Lookup(key)
	return ok
}

func (o *Object) Delete(key string) {
	if o.Has(key) {
		delete(o.values, key)
		o.keys = slices.Delete(o.keys, slices.Index(o.keys, key), slices.Index(o.keys, key)+1)
	}
}

func arrayIndex(key string) (uint64, bool) {
	if key == "" || (len(key) > 1 && key[0] == '0') {
		return 0, false
	}
	index, err := strconv.ParseUint(key, 10, 32)
	return index, err == nil && index < math.MaxUint32 && strconv.FormatUint(index, 10) == key
}

func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	keys := slices.Clone(o.keys)
	slices.SortStableFunc(keys, func(a, b string) int {
		ai, aok := arrayIndex(a)
		bi, bok := arrayIndex(b)
		switch {
		case aok && bok:
			if ai < bi {
				return -1
			}
			if ai > bi {
				return 1
			}
			return 0
		case aok:
			return -1
		case bok:
			return 1
		default:
			return 0
		}
	})
	return keys
}

// ToMap gives a shallow copy for shared wire DTOs. Nested ordered objects retain
// their identity, and callers needing source order should continue using Object.
func (o *Object) ToMap() types.Object[any] {
	result := make(types.Object[any])
	for _, key := range o.Keys() {
		if o.Get(key) != Undefined {
			result[key] = o.Get(key)
		}
	}
	return result
}

// AsObject supports ordered nodes and ordinary DTO maps. Maps have already lost
// authored order, so their non-index keys use a deterministic lexicographic order.
func AsObject(value any) (*Object, bool) {
	var fields map[string]any
	switch value := value.(type) {
	case *Object:
		return value, value != nil
	case map[string]any:
		fields = value
	case types.Object[any]:
		fields = value
	default:
		return nil, false
	}
	if fields == nil {
		return nil, false
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareUTF16)
	object := NewObject()
	for _, key := range keys {
		object.Set(key, fields[key])
	}
	return object, true
}

func IsSchemaObject(value any) bool {
	_, ok := AsObject(value)
	return ok
}

func AsArray(value any) ([]any, bool) {
	switch value := value.(type) {
	case []any:
		return value, value != nil
	case types.Array[any]:
		return value, true
	case []string:
		result := make([]any, len(value))
		for i, item := range value {
			result[i] = item
		}
		return result, true
	default:
		return nil, false
	}
}

func IsSchemaArray(value any) bool {
	array, ok := AsArray(value)
	if !ok {
		return false
	}
	for _, item := range array {
		if !IsSchemaObject(item) {
			return false
		}
	}
	return true
}

// Number is a JavaScript Number. It marshals non-finite values as JSON null,
// matching JSON.stringify; ordinary parsed finite numbers use float64.
type Number float64

func (n Number) MarshalJSON() ([]byte, error) {
	if math.IsInf(float64(n), 0) || math.IsNaN(float64(n)) {
		return []byte("null"), nil
	}
	return json.Marshal(float64(n))
}

func AsNumber(value any) (float64, bool) {
	switch n := value.(type) {
	case Number:
		return float64(n), true
	case json.Number:
		f, err := strconv.ParseFloat(string(n), 64)
		return f, err == nil || math.IsInf(f, 0)
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	default:
		return 0, false
	}
}

// ParseJSON decodes an ordered document with JavaScript's binary64 number
// semantics. Duplicate member names overwrite their value in the first position.
func ParseJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	result, err := decodeValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("unexpected trailing JSON value")
		}
		return nil, err
	}
	return result, nil
}

func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token := token.(type) {
	case json.Delim:
		switch token {
		case '{':
			obj := NewObject()
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				value, err := decodeValue(decoder)
				if err != nil {
					return nil, err
				}
				obj.Set(key.(string), value)
			}
			_, err := decoder.Token()
			return obj, err
		case '[':
			items := []any{}
			for decoder.More() {
				value, err := decodeValue(decoder)
				if err != nil {
					return nil, err
				}
				items = append(items, value)
			}
			_, err := decoder.Token()
			return items, err
		}
	case json.Number:
		number, _ := strconv.ParseFloat(string(token), 64)
		if math.IsInf(number, 0) {
			return Number(number), nil
		}
		if number == 0 {
			return float64(0), nil
		}
		return number, nil
	}
	return token, nil
}

func (o *Object) UnmarshalJSON(data []byte) error {
	value, err := ParseJSON(data)
	if err != nil {
		return err
	}
	object, ok := AsObject(value)
	if !ok {
		return fmt.Errorf("expected JSON object")
	}
	*o = *object
	return nil
}

func (o *Object) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	for _, key := range o.Keys() {
		value := o.Get(key)
		if value == Undefined {
			continue
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		encodedKey, err := StringifyJSON(key)
		if err != nil {
			return nil, err
		}
		encodedValue, err := StringifyJSON(value)
		if err != nil {
			return nil, err
		}
		buf.Write(encodedKey)
		buf.WriteByte(':')
		buf.Write(encodedValue)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// stringifyJSON preserves the object enumeration order used by JSON.stringify.
func StringifyJSON(value any) ([]byte, error) {
	if number, ok := AsNumber(value); ok {
		if math.IsInf(number, 0) || math.IsNaN(number) {
			return []byte("null"), nil
		}
		if number == 0 {
			return []byte("0"), nil
		}
		return json.Marshal(number)
	}
	if object, ok := AsObject(value); ok {
		return object.MarshalJSON()
	}
	if array, ok := AsArray(value); ok {
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i, item := range array {
			if i > 0 {
				buf.WriteByte(',')
			}
			if item == Undefined {
				item = nil
			}
			encoded, err := StringifyJSON(item)
			if err != nil {
				return nil, err
			}
			buf.Write(encoded)
		}
		buf.WriteByte(']')
		return buf.Bytes(), nil
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	// Go escapes U+2028 and U+2029 even with EscapeHTML disabled. Decode
	// quoted strings directly to retain the JavaScript JSON.stringify spelling.
	if str, ok := value.(string); ok {
		return quoteJSONString(str), nil
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func quoteJSONString(s string) []byte {
	var buf strings.Builder
	buf.WriteByte('"')
	for _, c := range s {
		switch c {
		case '"', '\\':
			buf.WriteByte('\\')
			buf.WriteRune(c)
		case '\b':
			buf.WriteString("\\b")
		case '\f':
			buf.WriteString("\\f")
		case '\n':
			buf.WriteString("\\n")
		case '\r':
			buf.WriteString("\\r")
		case '\t':
			buf.WriteString("\\t")
		default:
			if c < 0x20 {
				fmt.Fprintf(&buf, "\\u%04x", c)
			} else {
				buf.WriteRune(c)
			}
		}
	}
	buf.WriteByte('"')
	return []byte(buf.String())
}

func compareUTF16(a, b string) int {
	return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
}
