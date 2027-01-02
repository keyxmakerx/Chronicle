package entities

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// sheet_history.go is the model and the pure rules of a sheet's history:
// every change to a page's field values, kept so a change nobody wanted can
// be undone. Page history keeps the title and text; this keeps the rest.

// SheetHistoryLabel marks a write that put values back from the history, so
// its own row reads "put back" and can be undone like any other.
const SheetHistoryLabel = "sheet history"

// SheetSwitchLabel marks the row a category field switch leaves on each page
// it moved values on. Such a row is a line in the history: it isn't undone
// here (switching back is the category's), and nothing older than it can be
// put back, since those changes name fields as they were before the switch.
const SheetSwitchLabel = "category fields"

// isSheetSwitch reports whether a row is a field switch's.
func isSheetSwitch(e SheetHistoryEntry) bool { return e.SourceLabel == SheetSwitchLabel }

// Sheet history keeps every change from the last sheetHistoryKeepDays, and
// never fewer than the newest sheetHistoryKeepMin whatever their age, up to
// sheetHistoryCeiling rows per page so a busy sync can't grow it forever.
const (
	sheetHistoryKeepDays = 60
	sheetHistoryKeepMin  = 100
	sheetHistoryCeiling  = 1000
)

// A burst of writes from Foundry or an import (stamina ticking down through a
// fight) folds into one row while it keeps touching the same fields. A
// person's own presses never fold, so one slip undoes alone.
const (
	sheetFoldWindow  = 10 * time.Minute
	sheetFoldMaxSpan = time.Hour
)

// Who besides the Director team may open sheet history, as stored in
// sheet_history_access.audience.
const (
	SheetAudienceScribes = "scribes"
	SheetAudiencePlayers = "players"
)

// SheetFieldChange is one field a write changed. Old or New is nil when the
// field was blank on that side.
type SheetFieldChange struct {
	Key string `json:"key"`
	Old any    `json:"old,omitempty"`
	New any    `json:"new,omitempty"`
}

// SheetHistoryEntry is one row of a sheet's history: who changed which
// fields, through which door, and when.
type SheetHistoryEntry struct {
	ID          int64
	CampaignID  string
	EntityID    string
	UserID      string
	SourceKind  string
	SourceLabel string
	Changes     []SheetFieldChange
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// UserName is the person's display name, joined on read.
	UserName string
}

// SheetHistoryAccess is a grant to one audience: until nil means until the
// Director takes it back.
type SheetHistoryAccess struct {
	Audience string
	Until    *time.Time
}

// Open reports whether the grant still holds at now.
func (a SheetHistoryAccess) Open(now time.Time) bool {
	return a.Until == nil || now.Before(*a.Until)
}

// sheetHistorySource reads the door a write came through. An unknown door is
// stored as kind "" and reads "Sync or import".
func sheetHistorySource(src changesource.Source, ok bool) (kind, label, userID string) {
	if !ok {
		return "", "", ""
	}
	return src.Kind, src.Label, src.UserID
}

// historyValueKey is a value in a form two writes can compare: JSON, whose maps
// are written with sorted keys, so 7 read back as float64 equals 7 sent as an
// int, and a list compares by its items. A value longer than sheetValueCap
// compares by its hash, so the stand-in kept for it still matches it.
func historyValueKey(v any) []byte {
	if v == nil {
		return nil
	}
	if h, ok := sheetValueHash(v); ok {
		return []byte(sheetHashPrefix + h)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(fmt.Sprintf("%v", v))
	}
	if len(b) > sheetValueCap {
		sum := sha256.Sum256(b)
		return []byte(sheetHashPrefix + hex.EncodeToString(sum[:]))
	}
	return b
}

// sheetValueCap bounds what one field of one row keeps, so a pasted wall of
// text can't grow the history without limit. A longer value is kept as its
// hash and length: the row still says it changed, but it can't be put back.
const sheetValueCap = 32 << 10

const (
	sheetHashKey    = "sheetHistoryHash"
	sheetHashPrefix = "sha256:"
)

// sheetValueKept is the value as a row stores it: itself, or for a value past
// sheetValueCap, a stand-in holding its hash and length.
func sheetValueKept(v any) any {
	if v == nil || isSheetValueTooLong(v) {
		return v
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) <= sheetValueCap {
		return v
	}
	sum := sha256.Sum256(b)
	return map[string]any{sheetHashKey: hex.EncodeToString(sum[:]), "bytes": float64(len(b))}
}

// sheetValueHash reads the hash out of a stand-in.
func sheetValueHash(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	h, ok := m[sheetHashKey].(string)
	return h, ok && h != ""
}

// isSheetValueTooLong reports whether v is a stand-in for a value too long to keep.
func isSheetValueTooLong(v any) bool {
	_, ok := sheetValueHash(v)
	return ok
}

func sameHistoryValue(a, b any) bool {
	return bytes.Equal(historyValueKey(a), historyValueKey(b))
}

// diffSheetFields lists the fields whose value differs between old and new,
// by key, so a row reads the same however the map was ordered.
func diffSheetFields(oldFields, newFields map[string]any) []SheetFieldChange {
	keys := make(map[string]struct{}, len(newFields))
	for k := range oldFields {
		keys[k] = struct{}{}
	}
	for k := range newFields {
		keys[k] = struct{}{}
	}
	var out []SheetFieldChange
	for k := range keys {
		o, n := oldFields[k], newFields[k]
		if sameHistoryValue(o, n) {
			continue
		}
		out = append(out, SheetFieldChange{Key: k, Old: sheetValueKept(o), New: sheetValueKept(n)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// sheetKindFolds reports whether writes through a door may share a row: only
// doors with no person pressing each time (Foundry, an import, an extension).
// A shop buy, a stash move or a crafting step is somebody's own act, and
// undoing the last one must not undo the ones before it.
func sheetKindFolds(kind string) bool {
	switch kind {
	case changesource.KindWeb, changesource.KindAI, changesource.KindShop, changesource.KindStash, changesource.KindCraft:
		return false
	}
	return true
}

// sheetFoldsInto reports whether a new write joins last instead of starting
// a row: only a door that folds (sheetKindFolds), from the same door and
// account, close in time, touching only fields last already holds. A Foundry push that takes a domain away touches a field the
// stamina ticks never did, so it gets a row of its own.
func sheetFoldsInto(last *SheetHistoryEntry, kind, label, userID string, changes []SheetFieldChange, now time.Time) bool {
	if last == nil || !sheetKindFolds(kind) {
		return false
	}
	if last.SourceKind != kind || last.SourceLabel != label || last.UserID != userID {
		return false
	}
	if now.Sub(last.UpdatedAt) > sheetFoldWindow || now.Sub(last.CreatedAt) > sheetFoldMaxSpan {
		return false
	}
	held := make(map[string]struct{}, len(last.Changes))
	for _, c := range last.Changes {
		held[c.Key] = struct{}{}
	}
	for _, c := range changes {
		if _, ok := held[c.Key]; !ok {
			return false
		}
	}
	return true
}

// foldSheetChanges joins next into last: each field keeps its first old value
// and takes the newest new one, and a field back where it began drops out.
func foldSheetChanges(last, next []SheetFieldChange) []SheetFieldChange {
	out := make([]SheetFieldChange, 0, len(last))
	newer := make(map[string]any, len(next))
	for _, c := range next {
		newer[c.Key] = c.New
	}
	for _, c := range last {
		if n, ok := newer[c.Key]; ok {
			c.New = n
		}
		if !sameHistoryValue(c.Old, c.New) {
			out = append(out, c)
		}
	}
	return out
}

// sheetUndoPatch is the write that undoes entry. keys picks fields ("Put back
// one part"); none means all. A field changed again since is put back only
// when it was picked by name, so undoing an old row never quietly overwrites
// a newer change; the skipped keys are returned for the message.
func sheetUndoPatch(entry *SheetHistoryEntry, keys []string, current map[string]any) (patch map[string]any, skipped []string) {
	picked := make(map[string]bool, len(keys))
	for _, k := range keys {
		picked[k] = true
	}
	patch = map[string]any{}
	for _, c := range entry.Changes {
		if len(keys) > 0 && !picked[c.Key] {
			continue
		}
		if sameHistoryValue(current[c.Key], c.Old) {
			continue
		}
		if !picked[c.Key] && !sameHistoryValue(current[c.Key], c.New) {
			skipped = append(skipped, c.Key)
			continue
		}
		patch[c.Key] = c.Old
	}
	return patch, skipped
}

// sheetBackToPatch is the write that returns the sheet to how it was right
// after a row: every field a later row changed takes the value it had before
// the first of those later rows. later may come in any order.
func sheetBackToPatch(later []SheetHistoryEntry, current map[string]any) map[string]any {
	sorted := append([]SheetHistoryEntry(nil), later...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	patch := map[string]any{}
	seen := map[string]bool{}
	for _, e := range sorted {
		for _, c := range e.Changes {
			if seen[c.Key] {
				continue
			}
			seen[c.Key] = true
			if !sameHistoryValue(current[c.Key], c.Old) {
				patch[c.Key] = c.Old
			}
		}
	}
	return patch
}

// sheetValueNames reads a value as the names it lists: a list of names or of
// objects with a name, or one name. ok is false for anything else.
func sheetValueNames(v any) (names []string, ok bool) {
	switch x := v.(type) {
	case nil:
		return nil, true
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, true
		}
		return []string{x}, true
	case []any:
		for _, item := range x {
			switch it := item.(type) {
			case string:
				if strings.TrimSpace(it) != "" {
					names = append(names, it)
				}
			case map[string]any:
				if n, _ := it["name"].(string); n != "" {
					names = append(names, n)
				} else {
					return nil, false
				}
			default:
				return nil, false
			}
		}
		return names, true
	}
	return nil, false
}

// sheetTakenAway counts what a row removed: names gone from a list or a pick,
// and values cleared. It is what the row's "took N things away" says.
func sheetTakenAway(changes []SheetFieldChange) int {
	n := 0
	for _, c := range changes {
		_, oldList := c.Old.([]any)
		_, newList := c.New.([]any)
		oldNames, ok1 := sheetValueNames(c.Old)
		newNames, ok2 := sheetValueNames(c.New)
		// Only a list loses names; a text or number that changed took nothing
		// away unless it was cleared (below).
		if ok1 && ok2 && (oldList || newList) {
			kept := make(map[string]bool, len(newNames))
			for _, s := range newNames {
				kept[strings.ToLower(strings.TrimSpace(s))] = true
			}
			for _, s := range oldNames {
				if !kept[strings.ToLower(strings.TrimSpace(s))] {
					n++
				}
			}
			continue
		}
		if c.Old != nil && c.New == nil {
			n++
		}
	}
	return n
}

// sheetLongText is how long a text may be before a row says "rewritten"
// rather than printing both sides.
const sheetLongText = 80

// historyValueText is a value as a row prints it: names joined, numbers without
// a trailing ".0", "none" for a blank.
func historyValueText(v any) string {
	if isSheetValueTooLong(v) {
		return "too long to keep"
	}
	switch x := v.(type) {
	case nil:
		return "none"
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case json.Number:
		return x.String()
	}
	if names, ok := sheetValueNames(v); ok {
		if len(names) == 0 {
			return "none"
		}
		return strings.Join(names, ", ")
	}
	return "changed"
}

// SheetValueText is a kept value in words, for a screen outside this package.
func SheetValueText(v any) string { return historyValueText(v) }

// sheetChangeIsLong reports whether either side is a long text, which a row
// shows as "rewritten" instead of printing it.
func sheetChangeIsLong(c SheetFieldChange) bool {
	for _, v := range []any{c.Old, c.New} {
		if s, ok := v.(string); ok && len([]rune(s)) > sheetLongText {
			return true
		}
	}
	return false
}

// sheetRowCanUndo reports whether the row still has something to put back
// against the sheet as it is now.
func sheetRowCanUndo(entry *SheetHistoryEntry, current map[string]any) bool {
	for _, c := range entry.Changes {
		if !sameHistoryValue(current[c.Key], c.Old) {
			return true
		}
	}
	return false
}
