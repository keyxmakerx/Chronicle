package mysteries

import (
	"context"
	"errors"
	"time"
)

// Archive is a campaign's mysteries as a copy or backup file holds them. A
// rumour that carries a clue is left out because rumours are not in that file;
// its page stays a way in.
type Archive struct {
	Mysteries []ArchiveMystery `json:"mysteries,omitempty"`
}

// ArchiveMystery is one mystery with its answers, in order.
type ArchiveMystery struct {
	Title   string          `json:"title"`
	Heading string          `json:"heading,omitempty"`
	Answers []ArchiveAnswer `json:"answers,omitempty"`
}

// ArchiveAnswer is one answer. Told is what players read, when they do.
type ArchiveAnswer struct {
	Body      string       `json:"body"`
	FoundAt   *time.Time   `json:"found_at,omitempty"`
	FoundPage string       `json:"found_page,omitempty"`
	Told      string       `json:"told,omitempty"`
	Ways      []ArchiveWay `json:"ways,omitempty"`
}

// ArchiveWay is one way in.
type ArchiveWay struct {
	EntityID string `json:"entity_id"`
	Name     string `json:"name"`
	Hint     string `json:"hint,omitempty"`
	Rumour   bool   `json:"rumour,omitempty"`
}

func (s *service) Export(ctx context.Context, campaignID string) (*Archive, error) {
	ms, err := s.repo.Board(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	if len(ms) == 0 {
		return nil, nil
	}
	var ids []string
	for _, m := range ms {
		for _, a := range m.Answers {
			for _, w := range a.Ways {
				ids = append(ids, w.EntityID)
			}
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		if names, err = s.pages.Names(ctx, campaignID, ids); err != nil {
			return nil, internal(err)
		}
	}
	out := &Archive{}
	for _, m := range ms {
		am := ArchiveMystery{Title: m.Title, Heading: m.Heading}
		for _, a := range m.Answers {
			aa := ArchiveAnswer{Body: a.Body, FoundAt: a.FoundAt, FoundPage: a.FoundPage, Told: a.Told}
			for _, w := range a.Ways {
				if name, live := names[w.EntityID]; live {
					aa.Ways = append(aa.Ways, ArchiveWay{EntityID: w.EntityID, Name: name, Hint: w.Hint, Rumour: w.RumourID != ""})
				}
			}
			am.Answers = append(am.Answers, aa)
		}
		out.Mysteries = append(out.Mysteries, am)
	}
	return out, nil
}

// Import writes an archive into a new campaign. page gives a page's new id.
// left says what did not come back. The file is the owner's own but may have
// been edited, so every line passes the same checks as typing it.
func (s *service) Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) ([]string, error) {
	var left []string
	v := Viewer{Director: true}
	for _, m := range a.Mysteries {
		id, err := s.AddMystery(ctx, campaignID, v, m.Title)
		if err != nil {
			left = append(left, "a mystery was not readable")
			continue
		}
		if err := s.SaveMystery(ctx, campaignID, v, id, MysteryInput{Heading: &m.Heading}); err != nil {
			left = append(left, m.Title+": its players' heading was not readable")
		}
		for _, an := range m.Answers {
			lost, err := s.importAnswer(ctx, campaignID, v, id, m.Heading, an, page)
			for _, l := range lost {
				left = append(left, m.Title+": "+l)
			}
			if err != nil {
				return left, err
			}
		}
	}
	return left, nil
}

func (s *service) importAnswer(ctx context.Context, campaignID string, v Viewer, mysteryID int64, heading string, an ArchiveAnswer, page func(string) (string, bool)) (left []string, err error) {
	id, err := s.AddAnswer(ctx, campaignID, v, mysteryID, an.Body)
	if err != nil {
		return []string{"an answer was not readable"}, nil
	}
	for _, w := range an.Ways {
		to, ok := page(w.EntityID)
		if !ok {
			left = append(left, "the page "+w.Name+" did not come back, so it is not a way in")
			continue
		}
		if _, err := s.AddWay(ctx, campaignID, v, id, WayInput{Page: to, Hint: &w.Hint}); err != nil {
			left = append(left, "the way in on "+w.Name+" was not readable")
			continue
		}
		if w.Rumour {
			left = append(left, "pick the rumour on "+w.Name+" again")
		}
	}
	if an.FoundAt == nil {
		return left, nil
	}
	found := Answer{ID: id, MysteryID: mysteryID, FoundAt: an.FoundAt}
	found.FoundPage, _ = page(an.FoundPage)
	if an.Told != "" {
		if found.Told, err = line(an.Told, MaxTold, "what players read", needTold); err != nil {
			left = append(left, "what players read was not readable")
			found.Told = ""
		}
		if heading, err = line(heading, MaxTitle, "a heading", ""); err != nil {
			heading = ""
		}
	}
	if err := s.repo.Find(ctx, campaignID, found, heading); err != nil && !errors.Is(err, errGone) {
		return left, internal(err)
	}
	return left, nil
}
