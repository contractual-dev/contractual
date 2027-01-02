// SPDX-License-Identifier: Apache-2.0

package releases

import (
	"strings"
	"testing"
)

func TestResolveReleaseID(t *testing.T) {
	first := Approval{Commit: strings.Repeat("a", 40), Words: "first-blue-moon"}
	collision := Approval{Commit: "aaaaaaa" + strings.Repeat("b", 33), Words: first.Words}
	if got, err := Resolve([]Approval{first, collision}, "aaaaaaa-first-blue-moon"); err == nil || got.Commit != "" {
		t.Fatalf("resolved an ambiguous release: %+v", got)
	}
	second := Approval{Commit: strings.Repeat("b", 40), Words: "next-red-sun"}
	for _, id := range []string{"aaaaaaa", "aaaaaaa-next-red-sun", "bbbbbbb-first-blue-moon", "ccccccc-first-blue-moon"} {
		if got, err := Resolve([]Approval{first, second}, id); err == nil || got.Commit != "" {
			t.Errorf("resolved an unknown release %q: %+v", id, got)
		}
	}
}

func TestHistoryKeepsIntroducingCommit(t *testing.T) {
	first := Change{strings.Repeat("a", 40), []byte(`{
		"producer":"acme/contracts","words":"first-blue-moon",
		"contracts":[{"name":"payments","version":"2.4.0"},{"name":"orders","version":"1.8.2"}]
	}`)}
	edit := Change{strings.Repeat("b", 40), []byte(`{
		"producer":"acme/contracts","words":"first-blue-moon",
		"contracts":[{"name":"orders","version":"1.8.2"},{"name":"payments","version":"2.4.0","sources":[]}]
	}`)}
	second := Change{strings.Repeat("c", 40), []byte(`{
		"producer":"acme/contracts","words":"next-red-sun",
		"contracts":[{"name":"orders","version":"1.8.3"}]
	}`)}
	history, err := History("acme/contracts", []Change{first, edit, second})
	if err != nil || len(history) != 2 {
		t.Fatalf("want two introductions, got %+v, %v", history, err)
	}
	for name, want := range map[string]string{"payments": first.Commit, "orders": second.Commit} {
		if got, ok := Latest(history, name); !ok || got.Commit != want {
			t.Errorf("wrong %s baseline: %+v, want %s", name, got, want)
		}
	}
	if _, ok := Latest(history, "inventory"); ok {
		t.Fatal("unapproved contract acquired a baseline")
	}
	if got, err := Resolve(history, "aaaaaaa-first-blue-moon"); err != nil || got.Commit != first.Commit {
		t.Fatalf("original approval missing: %+v, %v", got, err)
	}
}

func TestMalformedHistoryCannotProducePartialResults(t *testing.T) {
	const record = `{"producer":"acme/contracts","words":"first-blue-moon","contracts":[{"name":"payments","version":"2.4.0"}]}`
	first := Change{strings.Repeat("a", 40), []byte(record)}
	for name, invalid := range map[string]string{
		"truncated":       record[:20],
		"other producer":  strings.Replace(record, "acme", "other", 1),
		"incomplete ID":   strings.Replace(record, "first-blue-moon", "first", 1),
		"invalid version": strings.Replace(record, "2.4.0", "next", 1),
		"forged commit":   strings.Replace(record, "{", `{"approvalSha":"fake",`, 1),
		"forged ID":       strings.Replace(record, "{", `{"releaseId":"fake",`, 1),
		"duplicate name":  strings.Replace(record, "[", `[{"name":"payments","version":"1.0.0"},`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			bad := Change{strings.Repeat("b", 40), []byte(invalid)}
			if records, err := History("acme/contracts", []Change{first, bad}); err == nil || len(records) != 0 {
				t.Fatalf("invalid record produced %v, %v", records, err)
			}
		})
	}
}
