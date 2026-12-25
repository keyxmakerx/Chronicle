package mysteries

import (
	"context"
	"fmt"
	"time"
)

// BoardView is the DM Screen's card, already worded. It holds the answers, so
// it is built for a Director only.
type BoardView struct {
	CampaignID string
	Mysteries  []MysteryView
}

// MysteryView is one row of the card.
type MysteryView struct {
	ID    int64
	Title string
	// Sub is how much is found; Warn what could stall, "" when nothing could.
	Sub, Warn string
	Answers   []AnswerView
	First     bool
}

// AnswerView is one answer with its ways in.
type AnswerView struct {
	Answer
	// Question is its mystery's title.
	Question string
	// Heading is what the players' heading reads, or would start as.
	Heading string
	// Saved is the heading as stored, which Undo puts back.
	Saved string
	// FoundOn names the page it was found on; "" when that page is gone or it
	// came another way.
	FoundOn string
	// Sub words how many ways in it has. Risk says one missed clue, or none
	// left, could stall it.
	Sub  string
	Risk bool
	// Tip explains the risk in a sentence.
	Tip string
	// Fresh and Spent fill the three dots: ways still ahead, and ways the party
	// has already been through.
	Fresh, Spent int
	Ways         []WayView
	First        bool
}

// WayView is one way in.
type WayView struct {
	Way
	Name string
	Href string
	// Trashed is a page in the trash, which gives nothing away.
	Trashed bool
	Seen    bool
	Heard   string // the rumour's words, when one carries the clue
	Rumours []Rumour
}

// PageView is the page block: the answers this page gives away, and the ones
// it could.
type PageView struct {
	CampaignID string
	EntityID   string
	Here       []PageWay
	// Could lists the answers with no way in on this page yet.
	Could []MysteryView
}

// PageWay is this page's way in to one answer.
type PageWay struct {
	Answer AnswerView
	Way    WayView
	// Note is what the answer's standing means for this page.
	Note string
}

// KnownGroup is a heading players read with the lines under it.
type KnownGroup struct {
	Heading string
	Lines   []KnownLine
}

// KnownLine is one line players read. Page is "" when this reader can't open it.
type KnownLine struct {
	Body string
	Page string
	Href string
	At   time.Time
}

func pageHref(campaignID, entityID string) string {
	return "/campaigns/" + campaignID + "/entities/" + entityID
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// weigh works out the dots, the words and the warning from an answer's ways.
func weigh(a *AnswerView) {
	live, seen, heard := 0, 0, 0
	only := ""
	for _, w := range a.Ways {
		if w.Trashed {
			continue
		}
		live++
		only = w.Name
		if w.Heard != "" {
			heard++
		} else if w.Seen {
			seen++
		}
	}
	spent := seen + heard
	a.Fresh = min(SafeWays, live-spent)
	a.Spent = min(SafeWays-a.Fresh, spent)
	if a.FoundAt != nil {
		return
	}
	switch {
	case live == 0:
		a.Sub, a.Risk = "No way in yet. Add 3", true
		a.Tip = "Nothing gives this away yet. Three ways in is a safe number."
	case live < SafeWays:
		a.Sub, a.Risk = fmt.Sprintf("Only %s. Add %d more", plural(live, "way in", "ways in"), SafeWays-live), true
		a.Tip = "Miss both clues and nothing else gives this away. Three ways in is a safe number."
		if live == 1 {
			a.Tip = "If the party misses " + only + ", nothing else gives this away. Three ways in is a safe number."
		}
	case spent == live:
		a.Sub, a.Risk = "Every clue seen, still not found", true
		a.Tip = "The party has been through every way in. Add a new one, or point them back at one."
	default:
		a.Sub = plural(live, "way in", "ways in")
		switch {
		case seen > 0 && heard > 0:
			a.Sub += fmt.Sprintf(", %d already seen or heard", spent)
		case seen > 0:
			a.Sub += fmt.Sprintf(", %d already seen", seen)
		case heard > 0:
			a.Sub += fmt.Sprintf(", %d already heard", heard)
		}
	}
}

// builder holds the lookups one view needs.
type builder struct {
	campaignID string
	names      map[string]string
	seen       map[string]bool
	rumours    map[string][]Rumour
}

func (s *service) builder(ctx context.Context, campaignID string, ms []Mystery, v Viewer) (*builder, error) {
	var ids []string
	in := map[string]bool{}
	add := func(id string) {
		if id != "" && !in[id] {
			in[id] = true
			ids = append(ids, id)
		}
	}
	for _, m := range ms {
		for _, a := range m.Answers {
			add(a.FoundPage)
			for _, w := range a.Ways {
				add(w.EntityID)
			}
		}
	}
	b := &builder{campaignID: campaignID, names: map[string]string{}, rumours: map[string][]Rumour{}}
	if len(ids) == 0 {
		return b, nil
	}
	var err error
	if b.names, err = s.pages.Names(ctx, campaignID, ids); err != nil {
		return nil, internal(err)
	}
	if s.nights != nil {
		if b.seen, err = s.nights.Seen(ctx, campaignID, ids); err != nil {
			return nil, internal(err)
		}
	}
	for id := range b.names {
		if b.rumours[id], err = s.rumoursOn(ctx, campaignID, id, v); err != nil {
			return nil, internal(err)
		}
	}
	return b, nil
}

// headingFor is what the players' heading reads now, or would start as: the
// question itself until the Director has shown an answer under other words.
func headingFor(m Mystery) string {
	if m.Heading != "" {
		return m.Heading
	}
	for _, a := range m.Answers {
		if a.Told != "" {
			return ""
		}
	}
	return m.Title
}

func (b *builder) mystery(m Mystery, heading string) MysteryView {
	mv := MysteryView{ID: m.ID, Title: m.Title}
	found, risk := 0, 0
	for i, a := range m.Answers {
		av := AnswerView{Answer: a, Question: m.Title, Heading: heading, Saved: m.Heading, FoundOn: b.names[a.FoundPage], First: i == 0}
		for _, w := range a.Ways {
			name, live := b.names[w.EntityID]
			wv := WayView{Way: w, Name: name, Href: pageHref(b.campaignID, w.EntityID), Trashed: !live,
				Seen: b.seen[w.EntityID], Rumours: b.rumours[w.EntityID]}
			wv.Heard = quoteOf(wv.Rumours, w.RumourID)
			av.Ways = append(av.Ways, wv)
		}
		weigh(&av)
		if a.FoundAt != nil {
			found++
		} else if av.Risk {
			risk++
		}
		mv.Answers = append(mv.Answers, av)
	}
	mv.Sub = "No answers yet"
	if len(m.Answers) > 0 {
		mv.Sub = fmt.Sprintf("%d of %d found", found, len(m.Answers))
	}
	if risk > 0 {
		mv.Warn = fmt.Sprintf("%d at risk", risk)
	}
	return mv
}

func (s *service) Screen(ctx context.Context, campaignID string, v Viewer) (*BoardView, bool, error) {
	if err := director(v); err != nil {
		return nil, false, err
	}
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return nil, false, err
	}
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return nil, false, err
	}
	b, err := s.builder(ctx, campaignID, ms, v)
	if err != nil {
		return nil, false, err
	}
	view := &BoardView{CampaignID: campaignID}
	for i, m := range ms {
		mv := b.mystery(m, headingFor(m))
		mv.First = i == 0
		view.Mysteries = append(view.Mysteries, mv)
	}
	return view, true, nil
}

// Summary is the card's one line when folded.
func (v *BoardView) Summary() string {
	if len(v.Mysteries) == 0 {
		return "None yet"
	}
	risk := 0
	for _, m := range v.Mysteries {
		for _, a := range m.Answers {
			if a.Risk {
				risk++
			}
		}
	}
	line := plural(len(v.Mysteries), "mystery", "mysteries")
	if risk > 0 {
		line += fmt.Sprintf(" · %d at risk", risk)
	}
	return line
}

func (s *service) OnPage(ctx context.Context, campaignID, entityID string, v Viewer) (*PageView, bool, error) {
	if err := director(v); err != nil {
		return nil, false, err
	}
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return nil, false, err
	}
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return nil, false, err
	}
	// Only the mysteries this page touches need their pages looked up.
	var touched []Mystery
	headings := map[int64]string{}
	view := &PageView{CampaignID: campaignID, EntityID: entityID}
	for _, m := range ms {
		headings[m.ID] = headingFor(m)
		here := Mystery{ID: m.ID, Title: m.Title, Heading: m.Heading}
		could := MysteryView{ID: m.ID, Title: m.Title}
		for _, a := range m.Answers {
			if wayOn(a.Ways, entityID) != nil {
				here.Answers = append(here.Answers, a)
			} else {
				could.Answers = append(could.Answers, AnswerView{Answer: a})
			}
		}
		if len(here.Answers) > 0 {
			touched = append(touched, here)
		}
		if len(could.Answers) > 0 {
			view.Could = append(view.Could, could)
		}
	}
	b, err := s.builder(ctx, campaignID, touched, v)
	if err != nil {
		return nil, false, err
	}
	for _, m := range touched {
		for _, a := range b.mystery(m, headings[m.ID]).Answers {
			for _, w := range a.Ways {
				if w.EntityID == entityID {
					view.Here = append(view.Here, PageWay{Answer: a, Way: w, Note: pageNote(a)})
				}
			}
		}
	}
	return view, true, nil
}

// pageNote says what the answer's standing means for the page in hand; "" for
// a found answer, which shows where and when instead.
func pageNote(a AnswerView) string {
	if a.FoundAt != nil {
		return ""
	}
	live := 0
	for _, w := range a.Ways {
		if !w.Trashed {
			live++
		}
	}
	if live == 1 {
		return "the only way in"
	}
	return plural(live, "way in", "ways in")
}

// knownGroups puts each mystery's lines together, the newest find first. open
// holds the names of the pages this reader may open.
func knownGroups(campaignID string, told []Told, open map[string]string) []KnownGroup {
	var out []KnownGroup
	at := map[int64]int{}
	for _, t := range told {
		i, ok := at[t.MysteryID]
		if !ok {
			i = len(out)
			at[t.MysteryID] = i
			out = append(out, KnownGroup{Heading: t.Heading})
		}
		l := KnownLine{Body: t.Body, At: t.At}
		if name := open[t.PageID]; name != "" {
			l.Page, l.Href = name, pageHref(campaignID, t.PageID)
		}
		out[i].Lines = append(out[i].Lines, l)
	}
	return out
}
