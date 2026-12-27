// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"slices"
	"strings"
	"testing"
)

func TestInspectionSelectors(t *testing.T) {
	all := []string{"2.4.0", "2.10.0", "3.0.0-beta.10", "3.0.0-beta.2", "3.1.0-beta.1", "3.2.0", "2.11.0-beta.1"}
	for _, tc := range []struct{ request, want string }{
		{"^2.4.0", "2.10.0"}, {"~2.4.0", "2.4.0"}, {"2.4.0", "2.4.0"},
		{"3.0.0-beta.2", "3.0.0-beta.2"}, {">=3.0.0-beta.1 <3.2.0", "3.0.0-beta.10"},
		{"^2.4.0 || >=3.0.0-beta.1 <3.2.0", "3.0.0-beta.10"},
		{"*", "3.2.0"}, {"2.9.9", ""}, {"3.0.0", ""}, {"latest", ""}, {"", ""}, {"^2.4.0 ||", ""},
	} {
		for range 2 {
			got, err := SelectVersion(tc.request, all)
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Errorf("%q selected %q, %v (want %q)", tc.request, got, err, tc.want)
			}
			slices.Reverse(all)
		}
	}
}

func TestNpmZeroRanges(t *testing.T) {
	// npm limits ~0.0.0 to patches below 0.1.0, even for an explicit beta.
	for _, tc := range []struct {
		selector  string
		available []string
		want      string
	}{
		{"~0.0.0", []string{"0.0.5", "0.1.0", "3.0.0"}, "0.0.5"},
		{"~0.0.0-beta.1", []string{"0.0.0-beta.2", "0.1.0"}, "0.0.0-beta.2"},
		{"~0.0.0 >=0.1.0-beta.1", []string{"0.1.0-beta.1"}, ""},
		{"~0.0.0 || ^2.0.0", []string{"0.0.5", "2.4.0", "3.0.0"}, "2.4.0"},
		{"* >=0.0.0-beta.1", []string{"0.0.0-beta.2"}, "0.0.0-beta.2"},
		{"*", []string{"0.0.0-beta.2"}, ""},
		{">=0.0.0 >=0.0.0-beta.1", []string{"0.0.0-beta.2"}, "0.0.0-beta.2"},
		{"^0.0.0 >=0.0.0-beta.1", []string{"0.0.0-beta.2", "0.0.1"}, "0.0.0-beta.2"},
		{"~0.0.0 >=0.0.0-beta.1", []string{"0.0.0-beta.2"}, "0.0.0-beta.2"},
	} {
		got, err := SelectVersion(tc.selector, tc.available)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%q selected %q, %v (want %q)", tc.selector, got, err, tc.want)
		}
	}
}

func TestReadNativeLock(t *testing.T) {
	const name = "@acme/payments-api"
	const root = `{"dependencies":{"@acme/payments-api":"^2.4.0"}}`
	const lock = `{"lockfileVersion":3,"packages":{"":` + root + `,"node_modules/@acme/payments-api":{"version":"2.4.0","integrity":"sha512-test","resolved":"https://registry.example/file.tgz"}}}`
	for _, v := range []string{"2", "3"} {
		pin, err := Locked(name, []byte(root), []byte(strings.Replace(lock, "3,", v+",", 1)))
		if err != nil || pin.Name != name || pin.Selector != "2.4.0" || pin.Integrity != "sha512-test" || pin.Resolved != "https://registry.example/file.tgz" {
			t.Fatalf("wrong pin %+v, %v", pin, err)
		}
	}
	if _, err := Locked(name, []byte(strings.ReplaceAll(root, "^2.4.0", "~0.0.0")), []byte(strings.ReplaceAll(lock, "^2.4.0", "~0.0.0"))); err == nil {
		t.Error("accepted a locked 2.4.0 package outside the declared ~0.0.0 range")
	}
	for _, tc := range []struct{ old, next string }{
		{"^2.4.0", "^2.3.0"}, {"3,", "1,"}, {"integrity", "missing"},
		{"node_modules/", "vendor/"}, {`"version":"2.4.0"`, `"version":"3.0.0"`},
		{`"version"`, `"link":true,"version"`}, {`"version"`, `"version":"2.5.0","version"`},
	} {
		if _, err := Locked(name, []byte(root), []byte(strings.Replace(lock, tc.old, tc.next, 1))); err == nil {
			t.Errorf("accepted invalid lock after %s -> %s", tc.old, tc.next)
		}
	}
}
