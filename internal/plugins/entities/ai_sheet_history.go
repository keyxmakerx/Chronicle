package entities

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// AISheetHistory is the `sheet-history` lookup (aiplug, ADR-071): a page's
// kept sheet changes, read through ReaderFor so an AI sees exactly what its
// person sees in the page's Sheet history. It only reads; undoing and putting
// a value back stay on the page.
type AISheetHistory struct {
	pages   EntityService
	history *SheetHistoryService
	// role is a member's role in the campaign, for a member's own key.
	role func(ctx context.Context, campaignID, userID string) (campaigns.Role, error)
}

// NewAISheetHistory builds the lookup. role reads a member's campaign role;
// a key whose role cannot be read is refused.
func NewAISheetHistory(pages EntityService, history *SheetHistoryService, role func(ctx context.Context, campaignID, userID string) (campaigns.Role, error)) *AISheetHistory {
	return &AISheetHistory{pages: pages, history: history, role: role}
}

var _ aiplug.Lookup = (*AISheetHistory)(nil)

// aiSheetRows caps the changes one answer lists; the page keeps more.
const aiSheetRows = 60

func (*AISheetHistory) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What:    "sheet-history",
		Aliases: []string{"sheet-changes", "sheet-log"},
		Keys:    "`page` (the page's name), `older` (the number an earlier answer ended with, for the changes before it)",
		Brief:   "a page's sheet history, newest first: who changed which sheet values, from what to what, and through which door (by hand, with AI, Foundry, a shop, crafting). The Director team always; a Scribe or a hero's own player only while the Director has opened the sheet history to them, and never a value they may not see",
		Tool: aiplug.Tool{
			Name: "sheet_history", Title: "Sheet history", Did: "Read a page's sheet history",
			Desc:       "A page's sheet history, newest first: when, who and through which door (by hand, with AI, Foundry, a shop, crafting, put back from history), and each sheet value that changed, from what to what, by the field's name and key. Values the reader may not see are left out. Undoing a change or putting a value back is done on the page, never by the AI.",
			PlayerDesc: "Your hero's sheet history, newest first, when the Director has opened it to players: when, who, and each value that changed from what to what. Values you may not see are left out.",
			Args: []aiplug.Arg{
				{Key: "page", Desc: "The page's name.", Required: true},
				{Key: "older", Desc: "The number an earlier answer ended with, to read the changes before it."},
			},
		},
	}
}

// Answer finds the page as the Actor sees it, then asks ReaderFor whether
// and what they may read. A page the Actor cannot see reads as no page.
func (l *AISheetHistory) Answer(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (string, string, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = strings.TrimSpace(r.Str("page"))
	}
	chip := "Sheet history"
	if name == "" {
		return chip, "", aiplug.BadRequestf("it needs `page`, the page's name")
	}
	chip += " · " + name
	e, err := l.pages.GetByNameSlug(ctx, campaignID, Slugify(name))
	if err != nil || e == nil || e.CampaignID != campaignID {
		return chip, "", aiplug.BadRequestf("no page called %s", aiplug.Quote(name))
	}
	perm, err := l.pages.CheckEntityAccess(ctx, e.ID, a.Role, a.UserID)
	if err != nil || perm == nil || !perm.CanView {
		return chip, "", aiplug.BadRequestf("no page called %s", aiplug.Quote(name))
	}
	director := a.CanAuthorDmOnly()
	var role campaigns.Role
	if !director {
		// The owner's what-players-see key is not a member's own and has no
		// audience of its own, so only a member's own key goes on.
		if !a.ReadsOwnNotes || a.UserID == "" || l.role == nil {
			return chip, "", aiplug.BadRequestf("the sheet history of %s is not open to this key", aiplug.Quote(e.Name))
		}
		if role, err = l.role(ctx, campaignID, a.UserID); err != nil {
			return chip, "", err
		}
	}
	et, err := l.pages.GetEntityTypeByID(ctx, e.EntityTypeID)
	if err != nil {
		return chip, "", err
	}
	reader, err := l.history.ReaderFor(ctx, campaignID, l.pages, e, et, director, role, a.UserID)
	if err != nil {
		return chip, "", err
	}
	if reader == nil {
		return chip, "", aiplug.BadRequestf("the sheet history of %s is not open to this key", aiplug.Quote(e.Name))
	}
	older, paged, err := r.Int("older")
	if err != nil || (paged && older < 1) {
		return chip, "", aiplug.BadRequestf("older: give the number an earlier answer ended with")
	}
	rows, err := l.history.ListBefore(ctx, e.ID, int64(older))
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Sheet history · %s\n\nNewest first. Times are UTC.\n\n", e.Name)
	var lines []string
	last, more := int64(0), "- …and older changes; ask again with `older: %d`"
	for _, row := range rows {
		var parts []string
		for _, c := range row.Changes {
			if !reader.Shown(c.Key) {
				continue
			}
			label := reader.Labels[c.Key]
			if label == "" || label == c.Key {
				label = "`" + c.Key + "`"
			} else {
				label += " (`" + c.Key + "`)"
			}
			parts = append(parts, fmt.Sprintf("%s %s → %s", label,
				aiplug.OneLine(historyValueText(c.Old), 120), aiplug.OneLine(historyValueText(c.New), 120)))
		}
		if len(parts) == 0 {
			continue
		}
		if len(lines) == aiSheetRows {
			lines, last = append(lines, fmt.Sprintf(more, last)), 0
			break
		}
		lines = append(lines, fmt.Sprintf("- %s, %s: %s", row.UpdatedAt.UTC().Format("2 Jan 2006 15:04"),
			sheetHistoryWho(row, ""), strings.Join(parts, "; ")))
		last = row.ID
	}
	// A full read may have stopped short of the kept rows, whether or not this
	// reader may see them.
	if last > 0 && len(rows) == sheetHistoryShown {
		lines = append(lines, fmt.Sprintf(more, rows[len(rows)-1].ID))
	}
	if len(lines) == 0 {
		b.WriteString("No sheet changes kept.\n")
		return chip, b.String(), nil
	}
	aiplug.WriteLines(&b, lines)
	return chip, b.String(), nil
}
