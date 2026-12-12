package history

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AI is the campaign history's part of the AI engine (aiplug, ADR-071): the
// `save-points` lookup and the `save-point` block, which asks to make one.
// Going back, renaming and deleting stay on the History page: the AI is
// never handed a way to replace the campaign or remove a copy of it.
type AI struct {
	svc      *Service
	recorder Recorder
	// member reports whether someone is still a member at player role or
	// above, as the page's guard requires; nil skips the check.
	member func(ctx context.Context, campaignID, userID string) (bool, error)
	// members lists who the Director team can give the history to, as the
	// page's access form does; nil refuses every access row.
	members MemberSource
}

// SetMembers gives the access block the same member list the History page's
// access form offers.
func (a *AI) SetMembers(m MemberSource) { a.members = m }

// SetMember adds the page guard's membership check to a granted member's read.
func (a *AI) SetMember(member func(ctx context.Context, campaignID, userID string) (bool, error)) {
	a.member = member
}

// NewAI builds the AI part. recorder may be nil; a made save point is then
// not written to the activity log.
func NewAI(svc *Service, recorder Recorder) *AI { return &AI{svc: svc, recorder: recorder} }

// Kind is the `save-point` block.
func (a *AI) Kind() aiplug.Kind { return savePointKind{a} }

// Lookup is the `save-points` lookup, also a tool on a connected AI app.
func (a *AI) Lookup() aiplug.Lookup { return savePointsLookup{a} }

var (
	_ aiplug.Kind    = savePointKind{}
	_ aiplug.Briefed = savePointKind{}
	_ aiplug.Lookup  = savePointsLookup{}
)

// aiPointsListed caps the save points one answer lists, newest first.
const aiPointsListed = 60

// canRead mirrors the History page's guard (canSee): the Director team, or
// a member's own key while the Director has given them the history. The
// owner's what-players-see key reads as a player with the owner's id, who
// never holds a grant, so it is refused too.
func (a *AI) canRead(ctx context.Context, campaignID string, act aiplug.Actor) (bool, error) {
	if act.CanAuthorDmOnly() {
		return true, nil
	}
	if !act.ReadsOwnNotes || act.UserID == "" {
		return false, nil
	}
	if a.member != nil {
		if ok, err := a.member(ctx, campaignID, act.UserID); err != nil || !ok {
			return false, err
		}
	}
	return a.svc.repo.HasGrant(ctx, campaignID, act.UserID, a.svc.now())
}

// canMake is what MakeSavePoint would refuse for a save point made by hand,
// checked without copying anything, so the review shows the refusal.
func (s *Service) canMake(ctx context.Context, campaignID string) error {
	if s.pause != nil && s.pause.Paused(campaignID) {
		return apperror.NewConflict("This campaign is going back right now.")
	}
	s.mu.Lock()
	making := s.making[campaignID]
	last := s.lastMade[campaignID]
	s.mu.Unlock()
	if making {
		return apperror.NewConflict("A save point is being made right now. Try again in a moment.")
	}
	if !last.IsZero() && s.now().Sub(last) < makeEvery {
		return apperror.NewConflict("A save point was made a moment ago. Try again in half a minute.")
	}
	points, err := s.repo.SavePoints(ctx, campaignID)
	if err != nil {
		return err
	}
	n := 0
	for _, p := range points {
		if p.Kind == KindYours {
			n++
		}
	}
	if n >= maxYours {
		return apperror.NewConflict(fmt.Sprintf("This campaign keeps %d save points already. Delete one you no longer need first.", maxYours))
	}
	return nil
}

// ---- the lookup -----------------------------------------------------------

type savePointsLookup struct{ a *AI }

func (savePointsLookup) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What:    "save-points",
		Aliases: []string{"save-point", "savepoints", "history"},
		Keys:    "none",
		Brief:   "the campaign's save points (whole copies of the campaign kept on the History page), newest first: name, what made it, when and how many pages and maps it holds. The Director team, or a member the Director gave the history to",
		Tool: aiplug.Tool{
			Name: "save_points", Title: "Save points", Did: "Listed the campaign's save points",
			Desc:       "The campaign's save points, newest first: each one's name, whether a person made it, it was made before a game night or Chronicle made it before going back, when, who made it, and how many pages and maps it holds. A save point is asked for with a `save-point` block in ask_for_changes; going back to one, renaming and deleting are done by the owner on the History page, never by the AI.",
			PlayerDesc: "The campaign's save points (whole copies of the campaign the Director can go back to), newest first, if the Director gave you the campaign's history; otherwise it is refused.",
		},
	}
}

func (l savePointsLookup) Answer(ctx context.Context, campaignID string, act aiplug.Actor, _ aiplug.Record) (string, string, error) {
	chip := "Save points"
	ok, err := l.a.canRead(ctx, campaignID, act)
	if err != nil {
		return chip, "", err
	}
	if !ok {
		return chip, "", aiplug.BadRequestf("only the Director team, or someone they gave the campaign's history to, can see its save points")
	}
	points, err := l.a.svc.repo.SavePoints(ctx, campaignID)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	b.WriteString("## Save points\n\n")
	if len(points) == 0 {
		b.WriteString("No save points yet.\n")
		return chip, b.String(), nil
	}
	yours := 0
	for _, p := range points {
		if p.Kind == KindYours {
			yours++
		}
	}
	fmt.Fprintf(&b, "%s; %d of the %d that people may keep are used. Times are UTC.\n\n",
		plural(len(points), "save point", "save points"), yours, maxYours)
	lines := make([]string, 0, len(points))
	for i, p := range points {
		if i >= aiPointsListed {
			lines = append(lines, fmt.Sprintf("- …and %d older", len(points)-i))
			break
		}
		lines = append(lines, "- "+aiPointLine(p))
	}
	aiplug.WriteLines(&b, lines)
	return chip, b.String(), nil
}

// aiPointLine words one save point as the History page's line does.
func aiPointLine(p SavePoint) string {
	at := p.CreatedAt.UTC().Format("2 Jan 2006 15:04")
	var made string
	switch p.Kind {
	case KindGameNight:
		made = "automatic, before a game night"
	case KindBeforeGoingBack:
		made = "made by Chronicle before going back"
	default:
		who := p.CreatedByName
		if who == "" {
			who = "someone who has left"
		}
		made = "made by " + who
	}
	return fmt.Sprintf("%s (%s, %s): %s, %s", aiplug.Quote(aiplug.OneLine(p.Name, 120)), made, at,
		plural(p.Pages, "page", "pages"), plural(p.Maps, "map", "maps"))
}

// ---- the block ------------------------------------------------------------

type savePointKind struct{ a *AI }

func (savePointKind) Name() string  { return "save-point" }
func (savePointKind) Label() string { return "Save point" }
func (savePointKind) Brief() string {
	return "save points: keep a whole copy of the campaign as it is now under a name, for the owner to go back to from the History page; going back, renaming and deleting stay with the owner"
}

func (savePointKind) Doc() string {
	return fmt.Sprintf("Keeps a whole copy of the campaign as it is now, listed on the History page under `name` (at most %d characters). Only `action: create`, and only on the Director's key; it takes no other key. It is made when the owner says yes, in the order of the paste, so a save point placed first keeps the campaign as it was before the rest of the paste is applied. One is refused while the campaign is going back, within half a minute of the last one, or when %d made by people are already kept. The AI never goes back to a save point, renames or deletes one; the owner does that on the History page. `what: save-points` lists them.\n\n```\n---\nkind: save-point\nname: Before the siege rewrite\n---\n```", maxNameLen, maxYours)
}

// plan is the review line and the name to save under, or why not.
func (k savePointKind) plan(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) (aiplug.Plan, string) {
	if !act.CanAuthorDmOnly() {
		return aiplug.Plan{Error: "only the Director team asks for a save point"}, ""
	}
	if r.Action != aiplug.ActionCreate {
		return aiplug.Plan{Error: "a save point can only be made (`action: create`); going back, renaming and deleting are done on the History page"}, ""
	}
	for key := range r.Fields {
		switch strings.ToLower(key) {
		case "kind", "action", "name", "reason":
		default:
			return aiplug.Plan{Error: "a save point takes only a name; remove `" + key + "` from the block"}, ""
		}
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return aiplug.Plan{Error: "a save point needs a name"}, ""
	}
	var warns []string
	if len([]rune(name)) > maxNameLen {
		name = string([]rune(name)[:maxNameLen])
		warns = append(warns, fmt.Sprintf("The name is cut to %d characters.", maxNameLen))
	}
	if err := k.a.svc.canMake(ctx, campaignID); err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}, ""
	}
	return aiplug.Plan{Summary: "keeps a copy of the whole campaign as it is now, as the save point " + aiplug.Quote(name), Warnings: warns}, name
}

func (k savePointKind) Plan(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) aiplug.Plan {
	p, _ := k.plan(ctx, campaignID, act, r)
	return p
}

// Apply re-plans, then makes the copy as a save point made by hand, by the
// owner who said yes, and logs it as the History page's button does.
func (k savePointKind) Apply(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) error {
	p, name := k.plan(ctx, campaignID, act, r)
	if p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	sp, err := k.a.svc.MakeSavePoint(ctx, campaignID, name, KindYours, act.UserID, "")
	if err != nil {
		return err
	}
	if k.a.recorder != nil {
		k.a.recorder.Record(ctx, campaignID, act.UserID, actionMade, map[string]any{"name": sp.Name, "via": "ai"})
	}
	return nil
}

// Export is empty: save points are read with `what: save-points`, and none
// is ever changed by name.
func (savePointKind) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }
