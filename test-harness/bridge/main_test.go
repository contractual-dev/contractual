// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestInvalidRequestsFailClosed(t *testing.T) {
	t.Parallel()
	cases := []string{
		`{"protocol":2,"method":"missing","params":{}}`,
		`{"protocol":1,"method":"missing","params":null}`,
		`{"protocol":1,"method":"missing","params":{}}`,
		`{"protocol":1,"method":"missing","params":{}} {}`,
		`{"protocol":1,"method":"missing","params":{},"unexpected":true}`,
	}
	for _, input := range cases {
		var output bytes.Buffer
		err := handle(strings.NewReader(input), &output, map[string]operation{}, func(method string) error {
			t.Fatalf("unexpected dispatch of %q", method)
			return nil
		})
		if err == nil || output.Len() != 0 {
			t.Fatalf("invalid request %s returned response %q and error %v", input, output.String(), err)
		}
	}
}

func TestDecodeRetainsMissingAndNull(t *testing.T) {
	t.Parallel()
	var params struct {
		Missing json.RawMessage `json:"missing"`
		Null    json.RawMessage `json:"null"`
		Schema  json.RawMessage `json:"schema"`
	}
	if err := decode(strings.NewReader(`{"null":null,"schema":{"z":1,"a":2}}`), &params); err != nil {
		t.Fatal(err)
	}
	if params.Missing != nil || string(params.Null) != "null" || string(params.Schema) != `{"z":1,"a":2}` {
		t.Fatalf("unexpected decoded arguments: %#v", params)
	}
}
