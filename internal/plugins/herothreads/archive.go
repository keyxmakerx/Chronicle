package herothreads

import (
	"context"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// Archive is a campaign's hero threads as a copy or backup file holds them.
// Plans are left out: they name a night of the campaign it came from.
type Archive struct {
	Threads []ArchiveThread `json:"threads,omitempty"`
}

// ArchiveThread is one thread, in the order they were written.
type ArchiveThread struct {
	HeroID    string `json:"hero_id"`
	Body      string `json:"body"`
	AboutID   string `json:"about_id,omitempty"`
	Settled   bool   `json:"settled,omitempty"`
	WrittenOn string `json:"written_on"`
	// CameUpOn includes a page being seen, because what a night saw is not in
	// the file and the count of quiet nights would start too early without it.
	CameUpOn string   `json:"came_up_on,omitempty"`
	Follows  []string `json:"follows,omitempty"`
}

// everything reads for the file itself, which only the owner can ask for.
var everything = Viewer{Role: permissions.RoleOwner, Director: true}

func (s *service) Export(ctx context.Context, campaignID string) (*Archive, error) {
	threads, err := s.repo.All(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	if len(threads) == 0 {
		return nil, nil
	}
	rec, err := s.record(ctx, campaignID, threads)
	if err != nil {
		return nil, err
	}
	heroes := make([]string, len(threads))
	for i, t := range threads {
		heroes[i] = t.HeroID
	}
	// A hero in the trash is not in the file, so neither are its threads.
	live, err := s.pages.Openable(ctx, campaignID, heroes, everything)
	if err != nil {
		return nil, internal(err)
	}
	out := &Archive{}
	for _, t := range threads {
		if _, ok := live[t.HeroID]; !ok {
			continue
		}
		out.Threads = append(out.Threads, ArchiveThread{
			HeroID: t.HeroID, Body: t.Body, AboutID: t.AboutID, Settled: t.Settled,
			WrittenOn: t.WrittenOn, CameUpOn: rec.lastUp(t), Follows: t.Follows,
		})
	}
	return out, nil
}

// Import writes an archive into a new campaign. page gives a page's new id;
// a thread whose hero did not come back is dropped, and a missing page is
// simply not followed. left says what did not come back. The file may have
// been edited, so every line passes the same checks as typing it.
func (s *service) Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) ([]string, error) {
	var left []string
	v := everything
	for _, at := range a.Threads {
		hero, ok := page(at.HeroID)
		if !ok {
			left = append(left, "a hero did not come back, so a story thread of theirs is left out")
			continue
		}
		in := ThreadInput{Body: &at.Body}
		about, hasAbout := page(at.AboutID)
		if hasAbout {
			in.About = &about
		}
		id, err := s.importThread(ctx, campaignID, hero, v, in, at)
		if err != nil {
			left = append(left, "a story thread was not readable")
			continue
		}
		for _, f := range at.Follows {
			if to, ok := page(f); ok && to != about {
				if err := s.Follow(ctx, campaignID, v, id, to); err != nil {
					left = append(left, "a page that a story thread follows was not readable")
				}
			}
		}
	}
	return left, nil
}

func (s *service) importThread(ctx context.Context, campaignID, hero string, v Viewer, in ThreadInput, at ArchiveThread) (int64, error) {
	id, err := s.add(ctx, campaignID, hero, v, in, s.dayOr(at.WrittenOn, s.today()))
	if err != nil {
		return 0, err
	}
	if at.Settled {
		if err := s.Settle(ctx, campaignID, v, id, true); err != nil {
			return 0, err
		}
	}
	return id, done(s.repo.SetCameUp(ctx, campaignID, id, s.dayOr(at.CameUpOn, "")))
}

// dayOr is a day from a file, or other when it isn't one that has come.
func (s *service) dayOr(date, other string) string {
	if _, err := time.Parse(day, date); err != nil || date > s.today() {
		return other
	}
	return date
}
