// SPDX-License-Identifier: Apache-2.0

package core

import (
	"strconv"

	"github.com/contractual-dev/contractual/native/packages/types"
)

type compositionMatch struct {
	pairs   [][2]int
	removed []int
	added   []int
}

// Match exact members before pairing remaining members by their old position.
func matchCompositionOptions(old, newS []any) compositionMatch {
	var result compositionMatch
	usedOld, usedNew := make([]bool, len(old)), make([]bool, len(newS))
	for i, a := range old {
		for j, b := range newS {
			if !usedNew[j] && DeepEqual(a, b) {
				result.pairs = append(result.pairs, [2]int{i, j})
				usedOld[i], usedNew[j] = true, true
				break
			}
		}
	}
	for i := range old {
		if !usedOld[i] && i < len(newS) && !usedNew[i] {
			result.pairs = append(result.pairs, [2]int{i, i})
			usedOld[i], usedNew[i] = true, true
		}
	}
	for i, used := range usedOld {
		if !used {
			result.removed = append(result.removed, i)
		}
	}
	for i, used := range usedNew {
		if !used {
			result.added = append(result.added, i)
		}
	}
	return result
}

func compareComposition(changes []RawChange, old, newS *Object, path string, depth int) []RawChange {
	for _, keyword := range []struct {
		key            string
		added, removed ChangeType
	}{
		{"anyOf", types.ChangeTypeAnyOfOptionAdded, types.ChangeTypeAnyOfOptionRemoved},
		{"oneOf", types.ChangeTypeOneOfOptionAdded, types.ChangeTypeOneOfOptionRemoved},
		{"allOf", types.ChangeTypeAllOfMemberAdded, types.ChangeTypeAllOfMemberRemoved},
	} {
		a, _ := AsArray(old.Get(keyword.key))
		b, _ := AsArray(newS.Get(keyword.key))
		matches := matchCompositionOptions(a, b)
		at := JoinPath(path, keyword.key)
		for _, i := range matches.removed {
			changes = append(changes, raw(JoinPath(at, strconv.Itoa(i)), keyword.removed, a[i], Undefined))
		}
		for _, i := range matches.added {
			changes = append(changes, raw(JoinPath(at, strconv.Itoa(i)), keyword.added, Undefined, b[i]))
		}
		disjoint := keyword.key == "oneOf" && hasDisjointConstBranches(a, b, matches)
		for _, pair := range matches.pairs {
			start := len(changes)
			changes = walkInternal(changes, a[pair[0]], b[pair[1]], JoinPath(at, strconv.Itoa(pair[1])), depth+1)
			if keyword.key == "oneOf" {
				if disjoint {
					for i := start; i < len(changes); i++ {
						if addition, ok := changes[i].PropertyAddition.Get(); ok {
							addition.DisjointOneOf = types.Some(true)
							changes[i].PropertyAddition = types.Some(addition)
						}
					}
				} else {
					uncertainPropertyAdditions(changes[start:])
				}
			}
		}
	}
	changes = compareKeyword(changes, old, newS, path, "not", types.ChangeTypeNotSchemaChanged, DeepEqual)
	// Combine changes to if, then and else into one diagnostic.
	a := NewObject(Member{"if", old.Get("if")}, Member{"then", old.Get("then")}, Member{"else", old.Get("else")})
	b := NewObject(Member{"if", newS.Get("if")}, Member{"then", newS.Get("then")}, Member{"else", newS.Get("else")})
	if !DeepEqual(a, b) {
		changes = append(changes, raw(JoinPath(path, "if"), types.ChangeTypeIfThenElseChanged, a, b))
	}
	return changes
}

func hasDisjointConstBranches(old, newS []any, matches compositionMatch) bool {
	if len(newS) < 2 || len(old) != len(newS) || len(matches.pairs) != len(newS) || len(matches.removed) > 0 || len(matches.added) > 0 {
		return false
	}
	first, ok := AsObject(newS[0])
	if !ok {
		return false
	}
	props, ok := AsObject(first.Get("properties"))
	if !ok {
		return false
	}
	for _, tagName := range props.Keys() {
		if disjointTag(old, newS, matches.pairs, tagName) {
			return true
		}
	}
	return false
}

func disjointTag(old, newS []any, pairs [][2]int, tagName string) bool {
	seen := make(map[string]bool)
	for _, pair := range pairs {
		a, aok := AsObject(old[pair[0]])
		b, bok := AsObject(newS[pair[1]])
		if !aok || !bok || b.Get("type") != "object" || b.Get("nullable") == true || a.Has("$ref") || b.Has("$ref") || a.Has("$schema") || b.Has("$schema") {
			return false
		}
		required, ok := AsArray(b.Get("required"))
		if !ok || !includes(required, tagName, StrictEqual) {
			return false
		}
		ap, _ := AsObject(a.Get("properties"))
		bp, _ := AsObject(b.Get("properties"))
		at, aok := AsObject(ap.Get(tagName))
		bt, bok := AsObject(bp.Get(tagName))
		if !aok || !bok || at.Has("$ref") || bt.Has("$ref") || at.Has("$schema") || bt.Has("$schema") {
			return false
		}
		tag, ok := at.Get("const").(string)
		if !ok || bt.Get("const") != tag || seen[tag] {
			return false
		}
		seen[tag] = true
	}
	return true
}

func uncertainPropertyAdditions(changes []RawChange) {
	for i, change := range changes {
		if addition, ok := change.PropertyAddition.Get(); ok {
			addition.Uncertain = types.Some(true)
			changes[i].PropertyAddition = types.Some(addition)
		}
	}
}
