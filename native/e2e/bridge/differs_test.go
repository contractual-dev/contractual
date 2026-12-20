// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

func TestRawChangeRestoresOrderAndPresence(t *testing.T) {
	t.Parallel()
	change, err := rawChange(json.RawMessage(`{"path":"/const","type":"enum-value-removed","oldValue":{"z":1,"__proto__":{},"a":2},"newValue":null}`))
	if err != nil {
		t.Fatal(err)
	}
	old, present := change.OldValue.Get()
	object, isObject := core.AsObject(old)
	if !present || !isObject || !slices.Equal(object.Keys(), []string{"z", "__proto__", "a"}) {
		t.Fatalf("raw old value lost its ordered own keys: %#v", old)
	}
	if !change.NewValue.IsNull() {
		t.Fatal("explicit null was lost")
	}

	change, err = rawChange(json.RawMessage(`{"path":"/const","type":"enum-value-removed","oldValue":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if !change.OldValue.IsNull() || change.NewValue.IsSet() {
		t.Fatal("explicit null and omitted new value were conflated")
	}
}
