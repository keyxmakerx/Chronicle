package rolls

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// AIRolls is the `rolls` lookup (aiplug): the campaign's roll log for the AI.
// It reads through Service.Search, so the log's own audience rule decides
// what each key sees; nothing here widens it. It only reads.
type AIRolls struct{ svc Service }

// NewAIRolls builds the lookup over the roll log service.
func NewAIRolls(svc Service) *AIRolls { return &AIRolls{svc: svc} }

var _ aiplug.Lookup = (*AIRolls)(nil)

// How many rolls one answer holds.
const (
	aiRollsRecent = 100
	aiRollsDay    = 300
)

func (*AIRolls) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What:    "rolls",
		Aliases: []string{"roll-log", "dice-log"},
		Keys:    "`date` (YYYY-MM-DD, UTC), `who` (part of the roller's name)",
		Brief:   "the roll log, newest first: when, who rolled, what for, the formula and dice, the total and any crit. With no keys the newest 100; with `date` up to 300 from that UTC day. A key reads the rolls its person may see in the log: everyone's public rolls, and only the Director's key reads Director-only and blind rolls",
		Tool: aiplug.Tool{
			Name: "rolls", Title: "Rolls", Did: "Looked at the roll log",
			Desc:       "The campaign's roll log, newest first: when, who rolled, what for, the formula, the dice, the total, and any crit. With no arguments, the newest 100. With `date` (YYYY-MM-DD, a UTC day), up to 300 rolls from that day. `who` keeps rolls whose roller's name contains it. The Director's key also reads Director-only and blind rolls, with each roll's mode.",
			PlayerDesc: "The roll log as you see it in Chronicle, newest first: when, who rolled, what for, the formula, the dice, the total, and any crit. With no arguments, the newest 100. With `date` (YYYY-MM-DD, a UTC day), up to 300 rolls from that day. `who` keeps rolls whose roller's name contains it. A blind roll shows only that it was made.",
			Args: []aiplug.Arg{
				{Key: "date", Desc: "One day, YYYY-MM-DD, in UTC."},
				{Key: "who", Desc: "Part of the roller's name."},
			},
		},
	}
}

// viewerFor is who the log reads as for this key. The Director team reads as
// Directors. A member's own key reads as that member, so their own Director-only
// and self rolls show; the owner's what-players-see key reads as nobody, so it
// gets the public log alone and never the owner's private rolls.
func viewerFor(a aiplug.Actor) Viewer {
	if a.CanAuthorDmOnly() {
		return Viewer{UserID: a.UserID, Director: true}
	}
	if a.ReadsOwnNotes {
		return Viewer{UserID: a.UserID}
	}
	return Viewer{}
}

func (l *AIRolls) Answer(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (string, string, error) {
	chip := "Rolls"
	f := Filter{Who: strings.TrimSpace(r.Str("who"))}
	limit := aiRollsRecent
	if r.Has("date") {
		d := r.Date("date")
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			return chip, "", aiplug.BadRequestf("date: %q is not a day written YYYY-MM-DD", d)
		}
		f.Day, limit = t, aiRollsDay
	}
	v := viewerFor(a)
	page, err := l.svc.Search(ctx, campaignID, v, f, limit)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	b.WriteString("## Rolls")
	if !f.Day.IsZero() {
		b.WriteString(" · " + f.Day.Format("2 Jan 2006"))
	}
	if f.Who != "" {
		b.WriteString(" · " + aiplug.Quote(f.Who))
	}
	b.WriteString("\n\nNewest first. Times are UTC.\n\n")
	if len(page.Rolls) == 0 {
		b.WriteString("No rolls to show.\n")
		return chip, b.String(), nil
	}
	layout := "2 Jan 15:04"
	if !f.Day.IsZero() {
		layout = "15:04"
	}
	lines := make([]string, 0, len(page.Rolls)+1)
	for _, rl := range page.Rolls {
		lines = append(lines, rollLine(rl, layout, v.Director))
	}
	if page.More {
		lines = append(lines, "- …and older rolls; give `date` to read one day at a time")
	}
	aiplug.WriteLines(&b, lines)
	return chip, b.String(), nil
}

// rollLine is one roll as a line. A blind roll the viewer may not read has no
// numbers in its view, so it reads as the stub the log shows.
func rollLine(r View, layout string, director bool) string {
	parts := []string{r.CreatedAt.UTC().Format(layout), r.RollerName}
	if r.Label != "" {
		parts = append(parts, aiplug.OneLine(r.Label, 120))
	}
	if r.Formula != "" {
		parts = append(parts, r.Formula)
	}
	if r.Hidden {
		parts = append(parts, "blind roll, result hidden")
	} else {
		if len(r.Dice) > 0 {
			dice := make([]string, 0, len(r.Dice))
			crit := ""
			for _, d := range r.Dice {
				taken := ""
				if d.Minus {
					taken = "-"
				}
				dice = append(dice, fmt.Sprintf("%sd%d=%d", taken, d.Sides, d.Value))
				switch d.Crit {
				case "succ":
					crit = "crit success"
				case "fail":
					crit = "crit fail"
				}
			}
			parts = append(parts, "dice "+strings.Join(dice, " "))
			if crit != "" {
				parts = append(parts, crit)
			}
		}
		if r.Total != nil {
			parts = append(parts, fmt.Sprintf("total %d", *r.Total))
		}
		if r.Outcome != "" {
			parts = append(parts, aiplug.OneLine(r.Outcome, 120))
		}
	}
	if r.Bent != "" {
		parts = append(parts, aiplug.OneLine(r.Bent, 120))
	}
	if director {
		parts = append(parts, "mode "+r.Mode)
	}
	return "- " + strings.Join(parts, " · ")
}
