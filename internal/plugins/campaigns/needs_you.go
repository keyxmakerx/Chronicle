package campaigns

// NeedsYouItem is one thing waiting on the owner, drawn like any other row of
// the page under "Needs you": its name, what is wrong in grey, and the whole
// row leading to it.
type NeedsYouItem struct {
	// ID names the queue, for a reader that words or picks rows itself.
	ID   string
	Lead string // the row's name
	Rest string // what is wrong, in a few words
	URL  string // where the row goes
	// State is the dot before the row: "warn" or "" for a plain dot. Amber
	// here means state only; the Director's amber edge is never used.
	State string
	// Count is how many things the row stands for, so the sidebar's count
	// is every waiting thing, not every kind; at least 1.
	Count int
}

// needsTotal adds up what the rows stand for.
func needsTotal(items []NeedsYouItem) int {
	n := 0
	for _, it := range items {
		n += max(it.Count, 1)
	}
	return n
}
