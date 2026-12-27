// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"maps"
	"slices"
	"strings"
)

type Page struct {
	Status   int
	Next     string
	Packages []Package
}

type Filter struct{ Owner, Type, Name string }

type Inventory struct {
	Status, Coverage string
	Names            []string
}

// Discover considers every supplied page. Never claim an empty inventory
// when a page or a candidate package could not be read.
func Discover(pages []Page, filter Filter) Inventory {
	names := map[string]bool{}
	visited := map[string]bool{}
	for i, page := range pages {
		switch page.Status {
		case 401, 403:
			return Inventory{Status: "denied"}
		case 429:
			return Inventory{Status: "rate-limited"}
		case 501:
			return Inventory{Status: "unsupported"}
		case 200:
		default:
			return Inventory{Status: "incomplete"}
		}
		if visited[page.Next] || (page.Next == "") != (i == len(pages)-1) {
			return Inventory{Status: "incomplete"}
		}
		visited[page.Next] = true
		for _, p := range page.Packages {
			c := Inspect(p)
			if c.Status == "unverified" {
				return Inventory{Status: "incomplete"}
			}
			owner, _, _ := strings.Cut(strings.TrimPrefix(p.Name, "@"), "/")
			if c.Status == "verified" && (filter.Owner == "" || owner == filter.Owner) &&
				(filter.Type == "" || c.Type == filter.Type) && (filter.Name == "" || c.Contract == filter.Name) {
				names[p.Name] = true
			}
		}
	}
	if len(pages) == 0 {
		return Inventory{Status: "incomplete"}
	}
	return Inventory{Status: "complete", Coverage: "accessible", Names: slices.Sorted(maps.Keys(names))}
}
