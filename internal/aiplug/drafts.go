package aiplug

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// PageFinder finds a page by the name an AI wrote.
type PageFinder interface {
	// FindPage is the page's id and stored name, ok false when there is none.
	FindPage(ctx context.Context, campaignID, name string) (id, stored string, ok bool, err error)
	// Slug is the key Record.Made files a page of this name under.
	Slug(name string) string
}

// NamedPage is a page a record names. ID is "" for one the same paste makes,
// which exists by the time the record is applied.
type NamedPage struct{ ID, Name string }

// Page finds the page a record names, or refuses in words for the reviewer.
func Page(ctx context.Context, pages PageFinder, campaignID string, r Record, name string) (NamedPage, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return NamedPage{}, BadRequestf("a page needs its name")
	}
	id, stored, ok, err := pages.FindPage(ctx, campaignID, name)
	switch {
	case err != nil:
		return NamedPage{}, err
	case ok:
		return NamedPage{ID: id, Name: stored}, nil
	case r.Made[pages.Slug(name)]:
		return NamedPage{Name: name}, nil
	}
	return NamedPage{}, BadRequestf("there is no page called %q", name)
}

// Items reads a list of entries, each a map of the given keys. An entry
// written as plain text is its first key. A key that isn't listed is refused,
// because a dropped one would leave the owner approving something else.
func Items(v any, what string, keys ...string) ([]map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, BadRequestf("`%s` must be a list", what)
	}
	known := map[string]bool{}
	for _, k := range keys {
		known[k] = true
	}
	out := make([]map[string]any, 0, len(list))
	for i, e := range list {
		m, isMap := e.(map[string]any)
		if !isMap {
			s, isText := e.(string)
			if !isText {
				return nil, BadRequestf("`%s` entry %d must be text or {%s}", what, i+1, strings.Join(keys, ", "))
			}
			m = map[string]any{keys[0]: s}
		}
		entry := make(map[string]any, len(m))
		var odd []string
		for k, val := range m {
			lk := strings.ToLower(strings.TrimSpace(k))
			if !known[lk] {
				odd = append(odd, k)
				continue
			}
			entry[lk] = val
		}
		if len(odd) > 0 {
			sort.Strings(odd)
			return nil, BadRequestf("`%s` entry %d has a key it doesn't take: %s", what, i+1, strings.Join(odd, ", "))
		}
		out = append(out, entry)
	}
	return out, nil
}

// LineOf is an entry's value as one line of text.
func LineOf(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.Join(strings.Fields(fmt.Sprint(v)), " ")
}
