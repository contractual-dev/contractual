// SPDX-License-Identifier: Apache-2.0

package publication

import (
	"strings"
	"testing"
)

func TestRejectInvalidPublicationBeforePlanning(t *testing.T) {
	for name, change := range map[string]func(*Member){
		"oversized package": func(m *Member) { m.Package = "@acme/" + strings.Repeat("a", 209) },
		"empty contract":    func(m *Member) { m.Contract = "" },
		"unscoped package":  func(m *Member) { m.Package = "payments-api" },
		"unsafe producer":   func(m *Member) { m.Producer = "/tmp/acme/contracts" },
		"credential in url": func(m *Member) { m.Registry = "https://user@a.invalid" },
		"ambiguous path":    func(m *Member) { m.Registry = "https://a.invalid/public/../private" },
		"unencrypted":       func(m *Member) { m.Registry = "http://registry.example.invalid" },
		"escaped path":      func(m *Member) { m.Registry = "https://a.invalid/%2e%2e" },
	} {
		t.Run(name, func(t *testing.T) {
			m := payments()
			change(&m)
			plan := PlanDelivery(absent(m))
			if plan.Decision != "approval-mismatch" || len(plan.Uploads) != 0 || len(plan.Verify) != 0 {
				t.Fatalf("unsafe plan: %+v", plan)
			}
		})
	}
}
