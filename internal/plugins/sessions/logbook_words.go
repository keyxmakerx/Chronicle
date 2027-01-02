package sessions

// The logbook's sentences: who was at a night, who is coming to one, and who
// may read a line. Kept apart from the markup so they can be tested as words.

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/templates/components"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// nameList joins names as a sentence does, "You" first when you is set. Every
// name is said: a count would hide who it means.
func nameList(names []string, you bool) string {
	all := names
	if you {
		all = append([]string{"You"}, names...)
	}
	if len(all) < 2 {
		return strings.Join(all, "")
	}
	return strings.Join(all[:len(all)-1], ", ") + " and " + all[len(all)-1]
}

// thereWords is "Priya, Tomas and Devin were there.", "" when nobody is known.
func thereWords(there []logbookPerson, viewerID string) string {
	var names []string
	you := false
	for _, p := range there {
		switch {
		case !p.There:
		case p.UserID == viewerID:
			you = true
		default:
			names = append(names, p.Name)
		}
	}
	list := nameList(names, you)
	if list == "" {
		return ""
	}
	verb := " were there."
	if !you && len(names) == 1 {
		verb = " was there."
	}
	return list + verb
}

// comingWords says who has answered what for a night still ahead, one short
// sentence each. A member left out of the count is left out here too.
func comingWords(n *GameNight, viewerID string) string {
	if n == nil {
		return ""
	}
	var out []string
	for _, group := range []struct {
		answer, one, many, you string
	}{
		{NightYes, "is coming", "are coming", "You’re coming"},
		{NightMaybe, "might come", "might come", "You might come"},
		{NightNo, "can’t", "can’t", "You can’t"},
		{NightNoAnswer, "hasn’t said", "haven’t said", "You haven’t said"},
	} {
		var names []string
		you := false
		for _, a := range n.Roster {
			switch {
			case a.Answer != group.answer || a.Excluded:
			// An answer owed again is said by the note beside the buttons.
			case a.UserID == viewerID && a.Recheck:
			case a.UserID == viewerID:
				you = true
			default:
				names = append(names, a.Name)
			}
		}
		switch {
		case you && len(names) == 0:
			out = append(out, group.you+".")
		case you || len(names) > 1:
			out = append(out, nameList(names, you)+" "+group.many+".")
		case len(names) == 1:
			out = append(out, names[0]+" "+group.one+".")
		}
	}
	return strings.Join(out, " ")
}

// undatedWords heads a night with no real date, keeping its in-world day.
func undatedWords(d *logbookDetail) string {
	if d == nil || d.DateNote.Words == "" {
		return "No date yet."
	}
	return strings.Replace(d.DateNote.Words, NoRealDateWords, "No date yet", 1) + "."
}

// audienceWords says who reads a line or note that not everyone does, "" for
// one the party reads.
func audienceWords(it NightItem, gm string) string {
	switch it.Audience {
	case AudienceParty:
		return ""
	case AudienceMe:
		return "Only you"
	case AudienceGM:
		if it.Mine {
			return "You and the " + gm
		}
		return "Only " + itemWriter(it) + " and the " + gm
	}
	return "Some people"
}

// itemWriter is who wrote a margin item, as this reader would say it.
func itemWriter(it NightItem) string {
	if it.Mine {
		return "You"
	}
	if it.AuthorName == "" {
		return "A member"
	}
	return it.AuthorName
}

// dayName is a date as an accessible name writes it.
func dayName(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return "this night"
	}
	return timeutil.FixedDate(d, timeutil.DateWeekday)
}

// dayForm is how a night's day is written under its name: a coming night says
// its weekday.
func dayForm(n logbookEntry) timeutil.DateForm {
	if (n.Ahead && !n.Cancelled) || n.Ongoing {
		return timeutil.DateWeekday
	}
	return n.Form
}

// afterDay is what follows the day with no space between: the wait, and the
// full stop that closes it when anything more is said.
func afterDay(n logbookEntry) string {
	switch {
	case (n.Ahead && !n.Cancelled || n.Ongoing) && n.Wait != "":
		return ", " + n.Wait + "."
	case n.Ahead || n.Cancelled || n.Ongoing || thereWords(n.There, "") != "":
		return "."
	}
	return ""
}

// saysMore is whether anything is said under the name: a night headed by its
// date with nobody known says nothing more.
func saysMore(n logbookEntry, viewerID string) bool {
	return n.Ahead || n.Ongoing || n.Cancelled || (n.Date != "" && n.ByDate == "") || thereWords(n.There, viewerID) != ""
}

// afterWords is the rest of the sentence under a night's name.
func afterWords(n logbookEntry, viewerID string) string {
	switch {
	case n.Cancelled:
		return " Cancelled."
	case n.Ahead || n.Ongoing:
		words := comingWords(n.Coming, viewerID)
		if n.ByDate != "" && n.Wait != "" {
			return capitalFirst(n.Wait) + ". " + words
		}
		return " " + words
	}
	return " " + thereWords(n.There, viewerID)
}

// dayThen writes a day and what follows it with no space between, which a
// template would add.
func dayThen(date string, form timeutil.DateForm, after string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if err := components.Day(date, form).Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, templ.EscapeString(after))
		return err
	})
}

// trashGameQuestion is asked before a repeating game goes to the Trash from
// one night's chapter, where the button could be read as meaning that night.
func trashGameQuestion(s *Session) string {
	return fmt.Sprintf("Move all of %s to the Trash? Every date goes, past nights and their recaps included, not only this one. If a date is still ahead, people who answered are told it was cancelled.", s.Name)
}
