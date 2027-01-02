// SPDX-License-Identifier: Apache-2.0

// The test bridge exposes native package calls to Vitest and Playwright.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const protocolVersion = 1

type request struct {
	Protocol int             `json:"protocol"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
}

type engineError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

type result struct {
	value    any
	warnings []string
	failure  *engineError
}

type response struct {
	Protocol int             `json:"protocol"`
	OK       bool            `json:"ok"`
	Value    json.RawMessage `json:"value,omitempty"`
	Warnings []string        `json:"warnings"`
	Error    *engineError    `json:"error,omitempty"`
}

type operation func(json.RawMessage) (result, error)

// bind decodes named arguments without conflating a missing value and JSON null.
// Domain operations receive their original JSON operands as json.RawMessage where needed.
func bind[P any](call func(P) (result, error)) operation {
	return func(raw json.RawMessage) (result, error) {
		var params P
		if err := decode(bytes.NewReader(raw), &params); err != nil {
			return result{}, fmt.Errorf("decode parameters: %w", err)
		}
		return call(params)
	}
}

func value(v any) result { return result{value: v} }

func returned(v any, warnings []string, kind string, err error) result {
	if err != nil {
		return result{warnings: warnings, failure: &engineError{Kind: kind, Message: err.Error()}}
	}
	return result{value: v, warnings: warnings}
}

func decode(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after JSON value")
	}
	return nil
}

func handle(input io.Reader, output io.Writer, operations map[string]operation, trace func(string) error) error {
	var req request
	if err := decode(input, &req); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}
	if req.Protocol != protocolVersion {
		return fmt.Errorf("unsupported protocol version %d", req.Protocol)
	}
	params := bytes.TrimSpace(req.Params)
	if len(params) == 0 || params[0] != '{' {
		return errors.New("params must be a JSON object")
	}
	call, ok := operations[req.Method]
	if !ok {
		return fmt.Errorf("unknown native bridge method %q", req.Method)
	}
	if err := trace(req.Method); err != nil {
		return fmt.Errorf("record native execution: %w", err)
	}
	outcome, err := call(params)
	if err != nil {
		return fmt.Errorf("%s: %w", req.Method, err)
	}
	warnings := outcome.warnings
	if warnings == nil {
		warnings = []string{}
	}
	res := response{Protocol: protocolVersion, OK: outcome.failure == nil, Warnings: warnings, Error: outcome.failure}
	if res.OK {
		res.Value, err = json.Marshal(outcome.value)
		if err != nil {
			return fmt.Errorf("encode native result: %w", err)
		}
	}
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(res); err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	return nil
}

func traceOperation(method string) error {
	tracePath := os.Getenv("CONTRACTUAL_NATIVE_TEST_TRACE")
	if !filepath.IsAbs(tracePath) {
		return errors.New("CONTRACTUAL_NATIVE_TEST_TRACE must be an absolute path")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(tracePath, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	return json.NewEncoder(file).Encode(struct {
		Kind       string `json:"kind"`
		Method     string `json:"method"`
		Executable string `json:"executable"`
		PID        int    `json:"pid"`
	}{"bridge", method, executable, os.Getpid()})
}

func main() {
	if filepath.Base(os.Args[0]) == "git" {
		if err := historyFixture(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := handle(os.Stdin, os.Stdout, nativeOperations(), traceOperation); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
