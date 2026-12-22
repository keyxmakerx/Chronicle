package aiplug

import (
	"sort"
	"strings"
)

// engineKeys ride on every block: the engine reads them itself.
var engineKeys = []string{"kind", "action", "name", "reason"}

// KeySet is a kind's own keys plus the engine's, for UnknownKeyWarnings.
func KeySet(own ...string) map[string]bool {
	m := make(map[string]bool, len(own)+len(engineKeys))
	for _, k := range engineKeys {
		m[k] = true
	}
	for _, k := range own {
		m[k] = true
	}
	return m
}

// UnknownKeyWarnings names each top-level key missing from known (a KeySet). The rest of the block still applies, so this
// warns and never blocks: a silent drop would let an AI, and the owner who
// approves it, believe a setting had been made.
func UnknownKeyWarnings(r Record, known map[string]bool, kind string) []string {
	var keys []string
	for k := range r.Fields {
		if !known[strings.ToLower(k)] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = "`" + k + "` is not a key of the " + kind + " block, so it was ignored"
	}
	return out
}
