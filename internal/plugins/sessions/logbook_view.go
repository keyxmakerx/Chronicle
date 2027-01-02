package sessions

// Putting the logbook together for one reader. Every recap passes serveRecap
// and recapReadable before anything looks at it, so a night whose recap is
// hidden from them shows as neither text nor "not written up".

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/nightlink"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// logbookAsk is the night an address names, and whether to start writing.
type logbookAsk struct {
	SessionID, Date string
	Write           bool
}

// logbookRead is one request's view of the logbook as it is built.
type logbookRead struct {
	h      *Handler
	c      *echo.Context
	cc     *campaigns.CampaignContext
	userID string
	now    time.Time
	today  string
}

// Logbook draws the page.
// GET /campaigns/:id/logbook[?night=<session>&date=YYYY-MM-DD&write=1]
func (h *Handler) Logbook(c *echo.Context) error {
	view, err := h.logbookData(c, logbookAsk{
		SessionID: c.QueryParam("night"), Date: c.QueryParam("date"), Write: c.QueryParam("write") == "1",
	}, false)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, logbookPage(view))
}

// LogbookNightFragment draws one night's section of the logbook.
// GET /campaigns/:id/logbook/night?session=<session>&date=YYYY-MM-DD&write=1
func (h *Handler) LogbookNightFragment(c *echo.Context) error {
	ask := logbookAsk{
		SessionID: c.QueryParam("session"), Date: c.QueryParam("date"), Write: c.QueryParam("write") == "1",
	}
	if ask.SessionID == "" {
		return apperror.NewNotFound("session not found")
	}
	view, err := h.logbookData(c, ask, true)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, logbookNight(view, view.Nights[0]))
}

// logbookData reads the logbook for this request. only leaves out every night
// but the one asked for.
func (h *Handler) logbookData(c *echo.Context, ask logbookAsk, only bool) (logbookView, error) {
	var view logbookView
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return view, apperror.NewMissingContext()
	}
	if h.logbook == nil {
		return view, apperror.NewNotFound("page not found")
	}
	r := &logbookRead{h: h, c: c, cc: asReader(c, cc), userID: auth.GetUserID(c)}
	r.now = time.Now().In(timeutil.LoadLocation(h.resolveViewerTZ(c, r.userID)))
	r.today = r.now.Format("2006-01-02")
	view = logbookView{
		CampaignID: cc.Campaign.ID, CampaignName: cc.Campaign.Name,
		CC: r.cc, ViewerID: r.userID, CSRFToken: middleware.GetCSRFToken(c),
	}

	// The asked night is checked first, so a wrong address is a 404 whatever
	// else the page would have held.
	var asked *Session
	var askedNight NightRecap
	if ask.SessionID != "" {
		var err error
		if asked, err = h.requireSessionInCampaign(c, ask.SessionID, cc.Campaign.ID); err != nil {
			return view, err
		}
		if askedNight, err = r.night(asked, ask.Date); err != nil {
			return view, err
		}
	}

	// written holds every night with anything stored, whether or not this
	// reader may see it: a hidden recap must never show as not written.
	written := map[string]bool{}
	first := "" // the earliest dated recap this reader can read
	if !only {
		var err error
		if first, err = r.writtenNights(&view, written); err != nil {
			return view, err
		}
		r.addUnwritten(&view, written, first, asked)
	}

	members := r.members()
	if asked != nil {
		at := view.indexOf(asked.ID, askedNight.Date)
		switch {
		case at < 0:
			view.Nights, at = insertByDate(view.Nights, r.entryFor(asked, askedNight))
		case view.Nights[at].Unwritten:
			// An empty place in the list holds nothing of the night itself.
			view.Nights[at] = r.entryFor(asked, askedNight)
		}
		view.Nights[at].Asked = true
	}
	if !only {
		if err := r.addCurrent(&view); err != nil {
			return view, err
		}
	}
	open := slices.IndexFunc(view.Nights, func(e logbookEntry) bool { return e.Asked })
	if open < 0 {
		// The night under way, else the latest played.
		if open = lastCurrent(view.Nights); open < 0 {
			open = latestPlayed(view.Nights, r.today)
		}
	}
	if open >= 0 {
		view.WriteUp = ""
		if err := r.openNight(&view.Nights[open], asked, askedNight, ask.Write, members); err != nil {
			return view, err
		}
	}
	for i := range view.Nights {
		if view.Nights[i].Current && !view.Nights[i].Open {
			if err := r.openNight(&view.Nights[i], nil, NightRecap{}, false, members); err != nil {
				return view, err
			}
		}
	}
	if !only {
		if err := r.addNext(&view, members); err != nil {
			return view, err
		}
	}
	r.decorate(&view, members)
	return view, nil
}

// underWay reports whether a night is current, meaning begun and either not
// over or dated today, and whether it is still going on.
func (r *logbookRead) underWay(date, hhmm, tz string, played bool) (current, ongoing bool) {
	start, ok := nightStart(date, hhmm, tz)
	if !ok || r.now.Before(start) {
		return false, false
	}
	ongoing = !played && !NightOver(date, hhmm, tz, r.now)
	return ongoing || date == r.today, ongoing
}

// addCurrent lists the nights that are current, written up or not. Without it
// tonight would leave the page between its start and the reader's midnight,
// being neither a night to come nor yet a played one.
func (r *logbookRead) addCurrent(view *logbookView) error {
	cid := r.cc.Campaign.ID
	// A night begun yesterday can still be going; one a day ahead of the
	// reader can have begun in its own zone.
	nights, err := r.h.svc.ListCalendarNights(r.c.Request().Context(), cid,
		r.now.AddDate(0, 0, -2).Format("2006-01-02"), r.now.AddDate(0, 0, 1).Format("2006-01-02"), r.today, nil)
	if err != nil {
		slog.Warn("sessions: finding the logbook's current night failed",
			slog.String("campaign_id", cid), slog.Any("error", err))
		return nil
	}
	for _, n := range nights {
		if current, _ := r.underWay(n.Date, n.Time, n.TZ, n.Played); !current {
			continue
		}
		at := view.indexOf(n.SessionID, n.Date)
		if at < 0 {
			s, err := r.h.requireSessionInCampaign(r.c, n.SessionID, cid)
			if err != nil {
				return err
			}
			night, err := r.night(s, n.Date)
			if err != nil {
				return err
			}
			if night.Date != n.Date {
				continue
			}
			view.Nights, at = insertByDate(view.Nights, r.entryFor(s, night))
		}
		view.Nights[at].Current = true
	}
	return nil
}

// addNext puts the campaign's coming night in the book, open so it can be
// answered where it stands. A night already listed is only marked.
func (r *logbookRead) addNext(view *logbookView, members []campaigns.CampaignMember) error {
	cid := r.cc.Campaign.ID
	next, err := r.h.svc.NextGameNight(r.c.Request().Context(), cid, r.now)
	if err != nil {
		slog.Warn("sessions: finding the logbook's next night failed",
			slog.String("campaign_id", cid), slog.Any("error", err))
	}
	// A night with no time counts as ahead all its day, so tonight can come
	// back here; the coming night is the one after it.
	for next != nil {
		if at := view.indexOf(next.SessionID, next.Date); at < 0 || !view.Nights[at].Current {
			break
		}
		if next, err = r.h.svc.NextGameNight(r.c.Request().Context(), cid, next.At.Add(time.Second)); err != nil {
			slog.Warn("sessions: finding the logbook's next night failed",
				slog.String("campaign_id", cid), slog.Any("error", err))
		}
	}
	if next == nil {
		return nil
	}
	at := view.indexOf(next.SessionID, next.Date)
	if at < 0 {
		s, err := r.h.requireSessionInCampaign(r.c, next.SessionID, cid)
		if err != nil {
			return err
		}
		night, err := r.night(s, next.Date)
		if err != nil {
			return err
		}
		view.Nights, at = insertByDate(view.Nights, r.entryFor(s, night))
	}
	view.Nights[at].Next = true
	if view.Nights[at].Open {
		return nil
	}
	return r.openNight(&view.Nights[at], nil, NightRecap{}, false, members)
}

// night settles which night of a session an address means. No date, a
// malformed one, or one the series has given away opens its default night,
// since no row records which night continues it.
func (r *logbookRead) night(s *Session, date string) (NightRecap, error) {
	ctx := r.c.Request().Context()
	if date != "" {
		n, err := r.h.svc.ResolveNight(ctx, s, date)
		if err == nil || apperror.SafeCode(err) != http.StatusBadRequest {
			return n, err
		}
	}
	n, err := r.h.svc.ResolveNight(ctx, s, pageNight(s, r.today))
	if apperror.SafeCode(err) == http.StatusBadRequest {
		return r.h.svc.ResolveNight(ctx, s, "")
	}
	return n, err
}

// writtenNights adds every night whose recap this reader can read, fills
// written, and returns the earliest date among those shown.
func (r *logbookRead) writtenNights(view *logbookView, written map[string]bool) (string, error) {
	h, cid := r.h, r.cc.Campaign.ID
	ctx := r.c.Request().Context()
	stored, err := h.logbook.Nights(ctx, cid, r.userID)
	if err != nil {
		return "", apperror.NewInternal(err)
	}
	served := make([]*Session, len(stored))
	for i := range stored {
		n := &stored[i]
		if recapReadable(n.RecapHTML, SinceViewer{DMTeam: true}) {
			written[nightKey(n.ID, n.Date)] = true
		}
		html := n.RecapHTML
		served[i] = &Session{ID: n.ID, CampaignID: cid, RecapHTML: &html}
	}
	h.serveRecaps(r.c, r.cc, served)

	first := ""
	for i, n := range stored {
		text := strPtrVal(served[i].RecapHTML)
		if !recapReadable(text, SinceViewer{DMTeam: r.cc.CanAuthorDmOnly()}) {
			continue
		}
		e := logbookEntry{
			ID: n.ID, Slot: n.Slot, Name: n.Name, Date: n.Date, Form: nightForm(n.Date, r.now), Away: n.Declined, HTML: text,
			Anchor:  logbookAnchor(n.ID, n.Slot),
			Href:    nightlink.Href(cid, n.ID, "", false),
			ByDate:  headedByDate(n.Name, n.Date, r.now),
			pageIDs: append(sanitize.MentionIDs(text), n.PageIDs...),
		}
		if n.Date != "" && (first == "" || n.Date < first) {
			first = n.Date
		}
		if (n.Repeats || n.Slot != "") && n.Date != "" {
			e.Href = nightlink.Href(cid, n.ID, n.Date, false)
		}
		if h.pictureShows(ctx, cid, n.PictureID) {
			e.Picture = n.PictureID
		}
		view.Nights = append(view.Nights, e)
	}
	return first, nil
}

// addUnwritten holds a place for each played night nobody wrote up. They start
// where the reader's story does. With no story yet, only a writer is pointed
// at the latest one. A writer who asked for a night of a series also gets that
// series' empty places, however far back the story starts.
func (r *logbookRead) addUnwritten(view *logbookView, written map[string]bool, first string, asked *Session) {
	cid := r.cc.Campaign.ID
	canWrite := r.cc.MemberRole >= campaigns.RoleScribe
	var series, bare []UnwrittenNight
	if canWrite && asked != nil && repeatsOn(asked) {
		series = seriesUnwritten(asked, written, r.today)
	}
	if first != "" || (len(view.Nights) == 0 && canWrite) {
		var err error
		if bare, err = r.h.svc.UnwrittenNights(r.c.Request().Context(), cid, written, first, r.today); err != nil {
			// The written story reads without the empty places.
			slog.Warn("sessions: finding the logbook's unwritten nights failed",
				slog.String("campaign_id", cid), slog.Any("error", err))
		}
	}
	if len(view.Nights) == 0 {
		if len(series) == 0 {
			if len(bare) > 0 {
				last := bare[len(bare)-1]
				view.WriteUp = nightlink.Href(cid, last.SessionID, last.Date, true)
			}
			return
		}
		bare = nil
	}
	listed := map[string]bool{}
	for _, n := range bare {
		listed[nightKey(n.SessionID, n.Date)] = true
	}
	for _, n := range series {
		if !listed[nightKey(n.SessionID, n.Date)] {
			bare = append(bare, n)
		}
	}
	slices.SortStableFunc(bare, func(a, b UnwrittenNight) int { return strings.Compare(a.Date, b.Date) })
	entries := make([]logbookEntry, 0, len(bare))
	for _, n := range bare {
		e := logbookEntry{
			ID: n.SessionID, Slot: n.Slot, Name: n.Name, Date: n.Date, Form: nightForm(n.Date, r.now), Unwritten: true,
			Anchor: logbookAnchor(n.SessionID, n.Slot),
			Href:   nightlink.Href(cid, n.SessionID, n.Date, false),
			ByDate: headedByDate(n.Name, n.Date, r.now),
		}
		if canWrite {
			e.WriteHref = nightlink.Href(cid, n.SessionID, n.Date, true)
		}
		entries = append(entries, e)
	}
	view.Nights = placeUnwritten(view.Nights, entries)
}

// entryFor is the entry of a night the list does not hold: one with nothing
// readable yet, cancelled, undated, before the reader's story or still ahead.
func (r *logbookRead) entryFor(s *Session, night NightRecap) logbookEntry {
	h, cid := r.h, r.cc.Campaign.ID
	ctx := r.c.Request().Context()
	view := night.On(s)
	written := recapReadable(strPtrVal(view.RecapHTML), SinceViewer{DMTeam: true})
	h.serveRecap(r.c, r.cc, view)
	// Calling a game off later does not call off a night it already wrote up.
	played := written && (s.IsRecurring || night.Slot != "")
	e := logbookEntry{
		ID: s.ID, Slot: night.Slot, Name: s.Name, Date: night.Date, Form: nightForm(night.Date, r.now),
		Anchor:    logbookAnchor(s.ID, night.Slot),
		Href:      nightlink.Href(cid, s.ID, "", false),
		ByDate:    headedByDate(s.Name, night.Date, r.now),
		Cancelled: s.Status == StatusCancelled && !played,
		stored:    written,
	}
	if (s.IsRecurring || night.Slot != "") && night.Date != "" {
		e.Href = nightlink.Href(cid, s.ID, night.Date, false)
	}
	if text := strPtrVal(view.RecapHTML); recapReadable(text, SinceViewer{DMTeam: r.cc.CanAuthorDmOnly()}) {
		e.HTML = text
		e.pageIDs = sanitize.MentionIDs(text)
	}
	for _, se := range s.Entities {
		e.pageIDs = append(e.pageIDs, se.EntityID)
	}
	// A night still to come is never "not written up".
	e.Unwritten = !written && !e.Cancelled && night.Date != "" && night.Date < r.today &&
		(night.Slot != "" || !movedAway(s))
	// With nothing to read, a night that has not passed is one to come.
	e.Ahead = !written && (e.Cancelled || night.Date == "" || night.Date >= r.today)
	if e.Unwritten && r.cc.MemberRole >= campaigns.RoleScribe {
		e.WriteHref = nightlink.Href(cid, s.ID, night.Date, true)
	}
	if h.pictures != nil {
		if id := h.nightPicture(ctx, cid, s.ID, night.Slot); id.ID != "" && !id.Hidden {
			e.Picture = id.ID
		}
	}
	return e
}

// insertByDate puts e before the first later night, an undated one last, and
// returns where it went.
func insertByDate(list []logbookEntry, e logbookEntry) ([]logbookEntry, int) {
	at := len(list)
	if e.Date != "" {
		if i := slices.IndexFunc(list, func(o logbookEntry) bool { return o.Date > e.Date }); i >= 0 {
			at = i
		}
	}
	return slices.Insert(list, at, e), at
}

// indexOf is where a night is listed, or -1.
func (v *logbookView) indexOf(sessionID, date string) int {
	return slices.IndexFunc(v.Nights, func(e logbookEntry) bool { return e.ID == sessionID && e.Date == date })
}

// lastCurrent is the latest listed night that is current, or -1.
func lastCurrent(list []logbookEntry) int {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Current {
			return i
		}
	}
	return -1
}

// latestPlayed is the night open when none is asked for: the latest dated by
// today, else the last there is, else -1.
func latestPlayed(list []logbookEntry, today string) int {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Date != "" && list[i].Date <= today {
			return i
		}
	}
	return len(list) - 1
}

// openNight marks e open and gives it its heading, its answers and the
// reader's tools. asked and askedNight are nil and empty when e was opened
// without being asked for.
func (r *logbookRead) openNight(e *logbookEntry, asked *Session, askedNight NightRecap, write bool, members []campaigns.CampaignMember) error {
	h, cid := r.h, r.cc.Campaign.ID
	ctx := r.c.Request().Context()
	e.Open = true
	s, night := asked, askedNight
	if s == nil {
		var err error
		if s, err = h.requireSessionInCampaign(r.c, e.ID, cid); err != nil {
			return err
		}
		if night, err = r.night(s, e.Date); err != nil {
			return err
		}
	}
	view := night.On(s)
	d := &logbookDetail{
		DateNote:    h.nightDateNote(ctx, r.cc, view),
		Summary:     strPtrVal(s.Summary),
		CreatorName: s.CreatorName,
		Status:      s.Status,
		LevelUp:     s.Status == StatusCompleted && r.cc.CanAuthorDmOnly(),
	}
	// The day is already said under the name, so the facts add the time. A
	// time that falls on another day for this reader keeps its date.
	if view.hasRealDate() && view.FormatScheduledTime() != "" {
		d.When = view.FormatScheduledFor(h.storedTZ(ctx, r.userID))
		if day, err := time.Parse("2006-01-02", night.Date); err == nil {
			d.When = strings.TrimPrefix(d.When, day.Format("Mon, Jan 2, 2006")+" · ")
		}
	}
	if s.IsRecurring {
		d.Repeats = s.RecurrenceLabel()
	}
	h.fillLookBack(ctx, r.cc, s, r.userID, d)
	e.Detail = d

	visible, err := h.svc.FilterEntitiesForViewer(ctx, cid, s.Entities, int(r.cc.VisibilityRole()), r.userID)
	if err != nil {
		return err
	}
	e.roles = map[string]string{}
	for _, se := range visible {
		if se.Role != EntityRoleMentioned {
			e.roles[se.EntityID] = se.Role
		}
	}

	current, ongoing := r.underWay(night.Date, strPtrVal(s.ScheduledTime), strPtrVal(s.ScheduledTZ), s.Status == StatusCompleted)
	if current && s.Status != StatusCancelled {
		e.Ahead, e.Ongoing = false, ongoing
		e.Unwritten = !ongoing && !e.stored && e.HTML == "" && (night.Slot != "" || !movedAway(s))
		e.WriteHref = ""
		if e.Unwritten && r.cc.MemberRole >= campaigns.RoleScribe {
			e.WriteHref = nightlink.Href(cid, s.ID, night.Date, true)
		}
	}

	if r.cc.IsMember && h.nightEntries != nil && night.Date != "" && (night.Date <= r.today || current) &&
		nightIsOn(s) && len(occurrenceDates(*s, night.Date, night.Date)) > 0 {
		d.LineDate = night.Date
	}
	if night.Date == "" || night.Date >= r.today || current {
		if night.Date >= r.today {
			e.Wait = waitWords(night.Date, r.today)
		}
		if e.Ongoing {
			e.Wait = "tonight"
		}
		e.Coming = r.coming(s, night.Date, members)
		d.AnswersOpen = r.cc.IsMember && e.Coming != nil && s.AcceptsRSVP() && !isPlayed(*s, gameNightsToday())
		if s.IsRecurring {
			d.AnswerDate = night.Date
		}
	}

	scribe := r.cc.MemberRole >= campaigns.RoleScribe
	if !scribe && !r.cc.CanAuthorDmOnly() {
		return nil
	}
	base := "/campaigns/" + cid + "/sessions/" + s.ID
	t := &logbookTools{
		SessionURL: base, PresenceURL: base + "/presence",
		CanEdit: true, CanTrash: r.cc.CanAuthorDmOnly(),
		CanComplete:    s.Status == StatusPlanned && !notYetPlayed(s, r.now),
		CanSetRealDate: d.DateNote.NoRealDate,
		CanSetPresence: h.presence != nil && night.Date != "" && night.Date <= r.today && s.Status != StatusCancelled,
	}
	if (s.IsRecurring || len(s.NightRecaps) > 0) && night.Date != "" {
		t.Query = "?date=" + night.Date
	}
	t.RecapURL, t.PictureURL = base+"/recap"+t.Query, base+"/picture"+t.Query
	if own, err := time.Parse("2006-01-02", strPtrVal(s.ScheduledDate)); err == nil && night.Date != strPtrVal(s.ScheduledDate) {
		t.Completes = own.Format("Jan 2")
	}
	if h.evenings != nil && isDirector(sightingViewer(r.c)) && night.Date != "" && nightIsOn(s) &&
		!notYetPlayed(&Session{ScheduledDate: &night.Date, ScheduledTZ: s.ScheduledTZ}, r.now) &&
		slices.Contains(occurrenceDates(*s, night.Date, night.Date), night.Date) {
		t.EveningURL = base + "/evening"
	}
	if s.IsRecurring || len(s.NightRecaps) > 0 {
		t.TrashAsk = trashGameQuestion(s)
	}
	t.CanWrite = scribe && r.cc.IsMember && recapOpen(view, r.today) && (night.Slot != "" || !movedAway(s))
	if t.CanWrite {
		t.Locked = h.serveRecap(r.c, r.cc, night.On(s))
		e.Writing = write && !t.Locked
		t.Picture = h.nightPicture(ctx, cid, s.ID, night.Slot)
		t.Picture.Query = t.Query
	}
	if e.Writing && t.EveningURL != "" {
		// A help beside the editor: the recap is written without it.
		if ev, err := h.evenings.Read(ctx, s, night.Date, sightingViewer(r.c)); err != nil {
			slog.Warn("sessions: the evening beside the recap failed", slog.String("campaign_id", cid), slog.Any("error", err))
		} else {
			d.Kept = ev.recapLines()
		}
	}
	row := *s
	row.Recap, row.RecapHTML, row.NightRecaps = nil, nil, nil
	// The dialog edits neither GM notes nor recap, so neither travels.
	row.Notes, row.NotesHTML = nil, nil
	row.Entities = visible
	t.Session = &row
	d.Tools = t
	return nil
}

// members is the campaign's roster, nil when it can't be read, which leaves
// names and attendance off the page.
func (r *logbookRead) members() []campaigns.CampaignMember {
	if r.h.memberLister == nil {
		return nil
	}
	list, err := r.h.memberLister.ListMembers(r.c.Request().Context(), r.cc.Campaign.ID)
	if err != nil {
		slog.Warn("sessions: listing members for the logbook failed", slog.Any("error", err))
		return nil
	}
	return list
}

// decorate adds what stands beside each night, in reads that don't grow with
// the number of nights. Each part is a help: the story reads without it.
func (r *logbookRead) decorate(view *logbookView, members []campaigns.CampaignMember) {
	h, cid := r.h, r.cc.Campaign.ID
	ctx := r.c.Request().Context()
	warn := func(what string, err error) {
		slog.Warn("sessions: the logbook's "+what+" failed", slog.String("campaign_id", cid), slog.Any("error", err))
	}

	var ids, sessionIDs []string
	var keys []NightKey
	asked, listed := map[string]bool{}, map[string]bool{}
	for _, e := range view.Nights {
		for _, id := range e.pageIDs {
			if !asked[id] {
				asked[id] = true
				ids = append(ids, id)
			}
		}
		keys = append(keys, NightKey{e.ID, e.Date})
		if !listed[e.ID] {
			listed[e.ID] = true
			sessionIDs = append(sessionIDs, e.ID)
		}
	}

	if h.logbookPages != nil && len(ids) > 0 {
		pages, err := h.logbookPages.LogbookPages(ctx, cid, ids, int(r.cc.VisibilityRole()), r.userID)
		if err != nil {
			warn("page names", err)
		}
		for i := range view.Nights {
			e := &view.Nights[i]
			e.Pages = pickPages(e.pageIDs, pages)
			for j, p := range e.Pages {
				if role := e.roles[p.ID]; role != "" {
					e.Pages[j].Kind = p.Kind + ", " + role
				}
			}
		}
	}

	if h.nightEntries != nil && len(keys) > 0 {
		margins, err := h.nightEntries.Margins(ctx, cid,
			permissions.RequestViewer(r.cc.VisibilityRole(), r.userID), keys)
		if err != nil {
			warn("margin", err)
		}
		names := make(map[string]string, len(members))
		for _, m := range members {
			names[m.UserID] = m.DisplayName
		}
		for i := range view.Nights {
			e := &view.Nights[i]
			e.Margin = margins[NightKey{e.ID, e.Date}]
			for j := range e.Margin {
				e.Margin[j].AuthorName = names[e.Margin[j].AuthorID]
			}
		}
	}

	r.markKnown(view, members)

	if h.presence != nil && len(sessionIDs) > 0 {
		rec, err := h.presence.Records(ctx, cid, sessionIDs)
		if err != nil {
			warn("attendance", err)
			return
		}
		for i := range view.Nights {
			e := &view.Nights[i]
			if e.Date == "" || e.Date > r.today || e.Cancelled {
				continue
			}
			if !e.Unwritten && !e.Ongoing {
				e.Away = rec.Away(e.ID, e.Date, r.userID)
			}
			for _, m := range members {
				e.There = append(e.There, logbookPerson{UserID: m.UserID, Name: m.DisplayName, There: rec.There(e.ID, e.Date, m.UserID)})
			}
		}
	}
}

// coming is the roster of a night that is planned, with the reader's own
// answer; nil when it is not planned or there is no member list. A night with
// no date has no place in the nights read, so its answers are its attendees'.
func (r *logbookRead) coming(s *Session, date string, members []campaigns.CampaignMember) *GameNight {
	if s.Status != StatusPlanned || len(members) == 0 {
		return nil
	}
	list := make([]NightMember, 0, len(members))
	for _, m := range members {
		list = append(list, NightMember{UserID: m.UserID, Name: m.DisplayName})
	}
	var night *GameNight
	if date == "" {
		rows := make([]nightRow, 0, len(s.Attendees))
		for _, a := range s.Attendees {
			rows = append(rows, nightRow{UserID: a.UserID, Status: a.Status, Excluded: a.ExcludedFromCount, Recheck: a.NeedsRecheck})
		}
		night = &GameNight{SessionID: s.ID, Name: s.Name, OrganizerID: s.CreatedBy}
		night.Roster, night.Tally = buildNightRoster(list, rows)
	} else {
		nights, err := r.h.svc.ListGameNights(r.c.Request().Context(), r.cc.Campaign.ID, date, date, gameNightsToday(), list)
		if err != nil {
			slog.Warn("sessions: reading the coming night's answers failed",
				slog.String("session_id", s.ID), slog.Any("error", err))
			return nil
		}
		for i := range nights {
			if nights[i].SessionID == s.ID {
				night = &nights[i]
				break
			}
		}
	}
	if night != nil {
		night.ForViewer(r.userID, r.cc.MemberRole >= campaigns.RoleOwner)
	}
	return night
}
