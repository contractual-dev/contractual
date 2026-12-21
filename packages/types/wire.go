// SPDX-License-Identifier: Apache-2.0

// Package types defines the shared configuration, governance and versioning
// types used by Contractual's native implementation.
package types

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Optional distinguishes an omitted field, explicit JSON null and a present
// value (including false, zero or an empty string). Use the json omitzero tag
// on optional struct fields so that the zero value is omitted.
type Optional[T any] struct {
	value *T
	set   bool
}

// Some constructs a present value. A nil interface represents explicit null.
func Some[T any](value T) Optional[T] {
	if any(value) == nil {
		return Null[T]()
	}
	return Optional[T]{value: &value, set: true}
}

// Null constructs a present, explicitly null value.
func Null[T any]() Optional[T] {
	return Optional[T]{set: true}
}

// IsSet reports whether a value or explicit null was supplied.
func (o Optional[T]) IsSet() bool { return o.set }

// IsNull reports whether explicit null was supplied.
func (o Optional[T]) IsNull() bool { return o.set && o.value == nil }

// IsZero reports whether the field was omitted, for json's omitzero tag.
func (o Optional[T]) IsZero() bool { return !o.set }

// Get returns the value and true when it is present and non-null.
func (o Optional[T]) Get() (T, bool) {
	if o.value == nil {
		var zero T
		return zero, false
	}
	return *o.value, true
}

// Or returns the fallback only when the field is omitted or explicitly null.
func (o Optional[T]) Or(fallback T) T {
	if value, ok := o.Get(); ok {
		return value
	}
	return fallback
}

func (o Optional[T]) MarshalJSON() ([]byte, error) {
	return encodeJSON(o.value)
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		*o = Null[T]()
		return nil
	}

	var value T
	if err := decodeJSON(data, &value); err != nil {
		return err
	}
	*o = Some(value)
	return nil
}

// Array is a JSON array. Its zero value serializes as [] so that an empty
// result collection has the same shape as a TypeScript array.
type Array[T any] []T

func (a Array[T]) MarshalJSON() ([]byte, error) {
	if a == nil {
		return []byte("[]"), nil
	}
	return encodeJSON([]T(a))
}

func (a *Array[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return errors.New("expected a JSON array, got null")
	}
	var values []T
	if err := decodeJSON(data, &values); err != nil {
		return err
	}
	*a = values
	return nil
}

// Object is a string-keyed JSON record. Its zero value serializes as {}.
type Object[T any] map[string]T

func (o Object[T]) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("{}"), nil
	}
	return encodeJSON(map[string]T(o))
}

func (o *Object[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return errors.New("expected a JSON object, got null")
	}
	var values map[string]T
	if err := decodeJSON(data, &values); err != nil {
		return err
	}
	*o = values
	return nil
}

// Leave HTML escaping to the enclosing encoder. Using json.Marshal here
// would pre-escape strings even when the caller has disabled HTML escaping.
func encodeJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

// Preserve JSON numbers inside unknown, potentially nested values.
func decodeJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
}

// enumValue accepts a raw string or an already typed member of the enum.
func enumValue[T ~string](value any) (T, bool) {
	switch v := value.(type) {
	case T:
		return v, true
	case string:
		return T(v), true
	default:
		return "", false
	}
}
