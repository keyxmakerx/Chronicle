package sessions

// A hero's log and a night's log share their lines: one stored row, carrying
// the hero it was written about. This file is what the hero's side asks for.
// Who reads a line is canReadLine's rule on both sides.

import (
	"context"
	"fmt"
	"html"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// HeroNight is the night a line written now would go on.
type HeroNight struct {
	SessionID, Date, Name string
	// On is whether the night is going on now.
	On bool
}

// HeroLine is one line shown in a hero's log, as the viewer may read it.
type HeroLine struct {
	NightItem
	SessionID, Date, NightName string
	// Own marks a line written about this hero, as opposed to one that only
	// names them.
	Own    bool
	ItemID string
}

// HeroQuery asks for a hero's lines.
type HeroQuery struct {
	CharacterID string
	// Names are matched in a line's plain text as whole words, case and all.
	// The caller leaves out a name that would not point at this hero alone.
	Names []string
	// OwnOnly leaves out lines that only name the hero.
	OwnOnly bool
	Limit   int
}

// HeroLines is the night log as a hero's log uses it.
type HeroLines interface {
	// HeroNight is the night going on now, else the latest that has begun;
	// nil when v cannot write or no night has begun.
	HeroNight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*HeroNight, error)
	// AddHeroLine writes in on HeroNight.
	AddHeroLine(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time, in NightLineInput) error
	// ListHeroLines returns newest first.
	ListHeroLines(ctx context.Context, campaignID string, v permissions.Viewer, q HeroQuery) ([]HeroLine, error)
	// RemoveHeroLine deletes v's own line about characterID, from the night too.
	RemoveHeroLine(ctx context.Context, campaignID, characterID, lineID string, v permissions.Viewer) error
}

var _ HeroLines = (*nightEntryService)(nil)

// heroRecentDays is how far back a series is walked first, so the walk's cap
// cannot stop it short of the present.
const heroRecentDays = 400

// BegunDates are the dates of s up to now's, for a list that groups things by
// night: its own, and for a series those of the last heroRecentDays too.
func BegunDates(s Session, now time.Time) []string {
	own, to := strPtrVal(s.ScheduledDate), now.UTC().Format(time.DateOnly)
	if own == "" {
		return nil
	}
	dates := occurrenceDates(s, now.UTC().AddDate(0, 0, -heroRecentDays).Format(time.DateOnly), to)
	if own <= to && !s.Skipped[own] && !slices.Contains(dates, own) {
		dates = append([]string{own}, dates...)
	}
	return dates
}

// heroOverfetch is how many candidates are read per line wanted, since SQL can
// only find a name roughly.
const heroOverfetch = 4

func (s *nightEntryService) HeroNight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*HeroNight, error) {
	sess, n, err := s.heroNight(ctx, campaignID, v, now)
	if err != nil || sess == nil {
		return nil, err
	}
	return n, nil
}

func (s *nightEntryService) heroNight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*Session, *HeroNight, error) {
	if s.lines == nil || !getsEntries(v) {
		return nil, nil, nil
	}
	// A day ahead covers every zone a night can be scheduled in.
	from, to := "1000-01-01", now.UTC().AddDate(0, 0, 1).Format("2006-01-02")
	recent := now.UTC().AddDate(0, 0, -heroRecentDays).Format("2006-01-02")
	planned, err := s.sessions.ListByDateRange(ctx, campaignID, from, to)
	if err != nil {
		return nil, nil, err
	}
	played, err := s.sessions.ListPlayedByDateRange(ctx, campaignID, from, to)
	if err != nil {
		return nil, nil, err
	}
	var best *Session
	var night *HeroNight
	var bestStart time.Time
	for _, sess := range append(planned, played...) {
		sess := sess
		if !nightIsOn(&sess) {
			continue
		}
		dates := occurrenceDates(sess, recent, to)
		if len(dates) == 0 {
			dates = occurrenceDates(sess, strPtrVal(sess.ScheduledDate), to)
		}
		for _, d := range dates {
			start, ok := nightStart(d, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
			if !ok || now.Before(start) || (best != nil && !start.After(bestStart)) {
				continue
			}
			best, bestStart = &sess, start
			night = &HeroNight{SessionID: sess.ID, Date: d, Name: sess.Name, On: now.Sub(start) < tonightWindow(&sess)}
		}
	}
	return best, night, nil
}

func (s *nightEntryService) AddHeroLine(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time, in NightLineInput) error {
	sess, night, err := s.heroNight(ctx, campaignID, v, now)
	if err != nil {
		return err
	}
	if sess == nil {
		return apperror.NewBadRequest("There is no game night to write on now. Reload the page and try again.")
	}
	_, err = s.AddLine(ctx, sess, night.Date, v, in)
	return err
}

func (s *nightEntryService) ListHeroLines(ctx context.Context, campaignID string, v permissions.Viewer, q HeroQuery) ([]HeroLine, error) {
	if s.lines == nil || q.CharacterID == "" || q.Limit <= 0 {
		return nil, nil
	}
	rows, err := s.lines.HeroLineRows(ctx, heroRowQuery{CampaignID: campaignID, ViewerID: v.UserID(), SeesDM: seesDM(v),
		CharacterID: q.CharacterID, Names: q.Names, OwnOnly: q.OwnOnly, Limit: q.Limit * heroOverfetch})
	if err != nil {
		return nil, err
	}
	kept := map[string]heroRow{}
	var lines []NightLineRow
	for _, r := range rows {
		if len(lines) == q.Limit {
			break
		}
		if !canReadLine(r.NightLineRow, v) {
			continue
		}
		if r.CharacterID != q.CharacterID && (q.OwnOnly || !namesHero(r.BodyHTML, q.CharacterID, q.Names)) {
			continue
		}
		kept[r.ID] = r
		lines = append(lines, r.NightLineRow)
	}
	// The same filter the night's page uses, so hidden mentions are unlinked
	// in one place.
	items, err := s.nightItems(ctx, campaignID, v, nil, nil, lines)
	if err != nil {
		return nil, err
	}
	out := make([]HeroLine, 0, len(items))
	for i := len(items) - 1; i >= 0; i-- {
		r := kept[items[i].ID]
		out = append(out, HeroLine{NightItem: items[i], SessionID: r.SessionID, Date: r.Date, NightName: r.NightName,
			Own: r.CharacterID == q.CharacterID, ItemID: r.ItemID})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out, nil
}

func (s *nightEntryService) RemoveHeroLine(ctx context.Context, campaignID, characterID, lineID string, v permissions.Viewer) error {
	if s.lines == nil || !getsEntries(v) {
		return apperror.NewNotFound("line not found")
	}
	l, err := s.lines.GetLine(ctx, lineID)
	if err != nil {
		return err
	}
	if l == nil || l.CampaignID != campaignID || l.CharacterID != characterID || l.UserID != v.UserID() {
		return apperror.NewNotFound("line not found")
	}
	return s.lines.DeleteLine(ctx, l.ID)
}

// heroNames asks, once, what the heroes of the lines v can read are called,
// up to max heroes. One v may not see is left out.
func (s *nightEntryService) heroNames(ctx context.Context, campaignID string, v permissions.Viewer, lines []NightLineRow, max int) (map[string]string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, l := range lines {
		if id := l.CharacterID; id != "" && !seen[id] && len(ids) < max && canReadLine(l, v) {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || s.pages == nil {
		return nil, nil
	}
	return s.pages.PageNames(ctx, campaignID, v, ids)
}

// namesHero reports whether a stored line links the hero's page or says one of
// names as a whole word. The words of a link to some other page are that
// page's name, not the hero's, and do not count.
func namesHero(body, characterID string, names []string) bool {
	for _, id := range lineMentions(body) {
		if id == characterID {
			return true
		}
	}
	var b strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(body))
	otherPage := false
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			text := strings.Join(strings.Fields(b.String()), " ")
			for _, n := range names {
				if hasWord(text, n) {
					return true
				}
			}
			return false
		case xhtml.StartTagToken:
			if t := z.Token(); t.DataAtom == atom.A {
				for _, a := range t.Attr {
					if a.Key == "data-mention-id" {
						otherPage = a.Val != characterID
					}
				}
			}
		case xhtml.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" {
				otherPage = false
				b.WriteByte(' ')
			}
		case xhtml.TextToken:
			if !otherPage {
				b.Write(z.Text())
			}
		}
	}
}

// hasWord reports whether word stands in text with no letter or digit against
// either end.
func hasWord(text, word string) bool { return wordAt(text, word) >= 0 }

// wordAt is where hasWord finds the word, or -1.
func wordAt(text, word string) int {
	if word == "" {
		return -1
	}
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return -1
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(word):])
		if !inWord(before) && !inWord(after) {
			return i
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		from = i + size
	}
}

// heroRowQuery is HeroQuery with who is asking.
type heroRowQuery struct {
	CampaignID, ViewerID, CharacterID string
	SeesDM, OwnOnly                   bool
	Names                             []string
	Limit                             int
}

type heroRow struct {
	NightLineRow
	NightName string
}

func (r *nightLineRepository) HeroLineRows(ctx context.Context, q heroRowQuery) ([]heroRow, error) {
	// The audience is filtered here too, so lines the viewer may not read
	// cannot use up the limit.
	readable := []string{"l.audience = ?"}
	args := []any{q.CampaignID, AudienceParty}
	if q.ViewerID != "" {
		readable = append(readable, "l.user_id = ?")
		args = append(args, q.ViewerID)
	}
	if q.SeesDM {
		readable = append(readable, "l.audience = ?")
		args = append(args, AudienceGM)
	}
	about := []string{"l.character_id = ?"}
	args = append(args, q.CharacterID)
	if !q.OwnOnly {
		like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
		about = append(about, "l.body_html LIKE BINARY ?")
		args = append(args, `%data-mention-id="`+like.Replace(q.CharacterID)+`"%`)
		for _, n := range q.Names {
			about = append(about, "l.body_html LIKE BINARY ?")
			// Stored text is escaped, so the name is looked for that way.
			args = append(args, "%"+like.Replace(html.EscapeString(n))+"%")
		}
	}
	args = append(args, q.Limit)
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+lineColumns+`, s.name
		FROM session_night_lines l
		INNER JOIN sessions s ON s.id = l.session_id AND s.deleted_at IS NULL
		WHERE l.campaign_id = ? AND (`+strings.Join(readable, " OR ")+`) AND (`+strings.Join(about, " OR ")+`)
		ORDER BY l.occurrence_date DESC, l.created_at DESC, l.id DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing a hero's night lines: %w", err)
	}
	defer rows.Close()
	var out []heroRow
	for rows.Next() {
		var h heroRow
		if err := scanLine(rows, &h.NightLineRow, &h.NightName); err != nil {
			return nil, fmt.Errorf("scanning a hero's night line: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
