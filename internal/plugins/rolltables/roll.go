package rolltables

import (
	"crypto/rand"
	"math"
	"math/big"
	"net/http"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Source returns a number in [0,1). It is injected so the pick is testable;
// production uses CryptoSource.
type Source func() float64

// CryptoSource draws from crypto/rand so a table rolled for the table cannot be
// predicted or replayed from a seed. It keeps 53 bits, the width of a float64
// mantissa, so every result is exact.
func CryptoSource() float64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<53))
	if err != nil {
		// crypto/rand failing means the OS has no entropy; refusing to roll is
		// safer than rolling something guessable.
		panic("rolltables: crypto/rand failed: " + err.Error())
	}
	return float64(n.Int64()) / (1 << 53)
}

// rollable reports whether a weight can be drawn. Zero, negative, NaN and
// infinite weights are never picked: an infinite one would starve every
// other line, and NaN poisons the running total.
func rollable(w float64) bool { return w > 0 && !math.IsInf(w, 0) }

// Pick chooses an entry's index by weight, or false when no entry has a
// weight above zero. A hand roll ignores each entry's When: those day
// conditions limit what a calendar day's roll may draw, and a Director rolling
// by hand wants the whole table.
func Pick(entries []Entry, src Source) (int, bool) {
	total, last := 0.0, -1
	for i, e := range entries {
		if rollable(e.Weight) {
			total += e.Weight
			last = i
		}
	}
	if last < 0 || math.IsInf(total, 0) {
		return 0, false
	}
	r := src() * total
	for i, e := range entries {
		if !rollable(e.Weight) {
			continue
		}
		if r < e.Weight {
			return i, true
		}
		r -= e.Weight
	}
	// Float rounding can leave r just past the final line; that line is the
	// right answer.
	return last, true
}

// TableSummary is a table as the sync API lists it: its size, never its text.
type TableSummary struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Visibility string  `json:"visibility"`
	Lines      int     `json:"lines"`
	Credit     *Credit `json:"credit,omitempty"`
}

// Summaries lists the document's tables without any entry text.
func Summaries(doc Document) []TableSummary {
	out := make([]TableSummary, 0, len(doc.Tables))
	for _, t := range doc.Tables {
		out = append(out, TableSummary{ID: t.ID, Name: t.Name, Visibility: visibilityOf(t), Lines: len(t.Entries), Credit: t.Credit})
	}
	return out
}

// visibilityOf names the default an empty visibility stands for, so a client
// never has to know that "" means "everyone".
func visibilityOf(t Table) string {
	if t.Visibility == "" {
		return "everyone"
	}
	return t.Visibility
}

// RolledTable names the table that was rolled.
type RolledTable struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
}

// RolledEntry is the line that came up.
type RolledEntry struct {
	Name  string `json:"name"`
	Brief string `json:"brief"`
}

// RollResult is one hand roll: Index is the line's place among Of lines.
type RollResult struct {
	Table RolledTable `json:"table"`
	Entry RolledEntry `json:"entry"`
	Index int         `json:"index"`
	Of    int         `json:"of"`
}

// Roll rolls one table of the document by id: 404 for an unknown table, 409
// when no line can come up.
func Roll(doc Document, tableID string, src Source) (RollResult, error) {
	for _, t := range doc.Tables {
		if t.ID != tableID {
			continue
		}
		i, ok := Pick(t.Entries, src)
		if !ok {
			return RollResult{}, &apperror.AppError{Code: http.StatusConflict, Type: "conflict", Message: "this table has no lines that can be rolled"}
		}
		e := t.Entries[i]
		return RollResult{
			Table: RolledTable{ID: t.ID, Name: t.Name, Visibility: visibilityOf(t)},
			Entry: RolledEntry{Name: e.Name, Brief: e.Brief},
			Index: i,
			Of:    len(t.Entries),
		}, nil
	}
	return RollResult{}, apperror.NewNotFound("rolling table not found")
}
