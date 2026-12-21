// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"regexp"
	"strings"
)

// The singular-word predicate follows pluralize 8.0.0, the inflection
// library used by Redocly's path-segment-plural rule. Only the tables and
// matching behavior needed by isSingular are used here.
var irregularSingulars = wordSet(`i me he she them myself yourself itself
herself himself themself is was has this that echo dingo volcano tornado
torpedo genus viscus stigma stoma dogma lemma schema anathema ox axe die
yes foot eave goose tooth quiz human proof carve valve looey thief groove
pickaxe passerby`)

var irregularPlurals = wordSet(`we us they them ourselves yourselves
themselves are were have these those echoes dingoes volcanoes tornadoes
torpedoes genera viscera stigmata stomata dogmata lemmata schemata
anathemata oxen axes dice yeses feet eaves geese teeth quizzes humans
proofs carves valves looies thieves grooves pickaxes passersby`)

var uncountableWords = wordSet(`adulthood advice agenda aid aircraft alcohol
ammo analytics anime athletics audio bison blood bream buffalo butter carp
cash chassis chess clothing cod commerce cooperation corps debris diabetes
digestion elk energy equipment excretion expertise firmware flounder fun
gallows garbage graffiti hardware headquarters health herpes highjinks
homework housework information jeans justice kudos labour literature
machinery mackerel mail media mews moose music mud manga news only personnel
pike plankton pliers police pollution premises rain research rice salmon
scissors series sewage shambles shrimp software species staff swine tennis
traffic transportation trout tuna wealth welfare whiting wildebeest
wildlife you`)

func wordSet(words string) map[string]bool {
	result := make(map[string]bool)
	for _, word := range strings.Fields(words) {
		result[word] = true
	}
	return result
}

var uncountableSuffix = regexp.MustCompile(`(?:pok[eé]mon|[^aeiou]ese|deer|fish|measles|o[iu]s|pox|sheep)$`)

type singularRule struct {
	pattern     *regexp.Regexp
	replacement string
}

// Rules are evaluated in reverse declaration order, as in pluralize.
// Replacements operate on the lowercased input, so restores of title/upper
// casing in the upstream singularize function are immaterial to isSingular.
var singularRules = []singularRule{
	{regexp.MustCompile(`s$`), ""},
	{regexp.MustCompile(`(ss)$`), "${1}"},
	{regexp.MustCompile(`(wi|kni|(?:after|half|high|low|mid|non|night|[^\w]|^)li)ves$`), "${1}fe"},
	{regexp.MustCompile(`(ar|(?:wo|[ae])l|[eo][ao])ves$`), "${1}f"},
	{regexp.MustCompile(`ies$`), "y"},
	{regexp.MustCompile(`\b([pl]|zomb|(?:neck|cross)?t|coll|faer|food|gen|goon|group|lass|talk|goal|cut)ies$`), "${1}ie"},
	{regexp.MustCompile(`\b(mon|smil)ies$`), "${1}ey"},
	{regexp.MustCompile(`\b((?:tit)?m|l)ice$`), "${1}ouse"},
	{regexp.MustCompile(`(seraph|cherub)im$`), "${1}"},
	{regexp.MustCompile(`(x|ch|ss|sh|zz|tto|go|cho|alias|[^aou]us|t[lm]as|gas|(?:her|at|gr)o|[aeiou]ris)(?:es)?$`), "${1}"},
	{regexp.MustCompile(`(analy|diagno|parenthe|progno|synop|the|empha|cri|ne)(?:sis|ses)$`), "${1}sis"},
	{regexp.MustCompile(`(movie|twelve|abuse|e[mn]u)s$`), "${1}"},
	{regexp.MustCompile(`(test)(?:is|es)$`), "${1}is"},
	{regexp.MustCompile(`(alumn|syllab|vir|radi|nucle|fung|cact|stimul|termin|bacill|foc|uter|loc|strat)(?:us|i)$`), "${1}us"},
	{regexp.MustCompile(`(agend|addend|millenni|dat|extrem|bacteri|desiderat|ov|symposi|curricul|quor)a$`), "${1}um"},
	{regexp.MustCompile(`(apheli|hyperbat|periheli|asyndet|noumen|phenomen|criteri|organ|prolegomen|hedr|automat)a$`), "${1}on"},
	{regexp.MustCompile(`(alumn|alg|vertebr)ae$`), "${1}a"},
	{regexp.MustCompile(`(cod|mur|sil|vert|ind)ices$`), "${1}ex"},
	{regexp.MustCompile(`(matr|append)ices$`), "${1}ix"},
	{regexp.MustCompile(`(pe)(rson|ople)$`), "${1}rson"},
	{regexp.MustCompile(`(child)ren$`), "${1}"},
	{regexp.MustCompile(`(eau)x?$`), "${1}"},
	{regexp.MustCompile(`men$`), "man"},
}

func isSingular(word string) bool {
	word = strings.ToLower(word)
	if irregularSingulars[word] {
		return true
	}
	if irregularPlurals[word] {
		return false
	}
	if word == "" || uncountableWords[word] || uncountableSuffix.MatchString(word) {
		return true
	}
	for i := len(singularRules) - 1; i >= 0; i-- {
		rule := singularRules[i]
		if rule.pattern.MatchString(word) {
			return rule.pattern.ReplaceAllString(word, rule.replacement) == word
		}
	}
	return true
}

func (e *engine) pluralPaths(v *visit) {
	const rule = "path-segment-plural"
	if !e.enabled(rule) || !strings.HasPrefix(v.key, "/") {
		return
	}
	segments := strings.Split(v.key[1:], "/")
	if truth(e.option(rule, "ignoreLastPathSegment")) && len(segments) > 0 {
		segments = segments[:len(segments)-1]
	}
	exceptions := list(e.option(rule, "exceptions"))
	for _, segment := range segments {
		if contains(exceptions, segment) || strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			continue
		}
		if isSingular(segment) {
			e.report(rule, v.at, fmt.Sprintf("path segment `%s` should be plural.", segment))
		}
	}
}
