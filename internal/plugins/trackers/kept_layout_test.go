package trackers

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type shownObserver struct{ got []Audience }

func (*shownObserver) TrackersChanged(string) {}
func (o *shownObserver) TrackersShownChanged(_ string, a Audience) {
	o.got = append(o.got, a)
}

// keptRig is a hero page with one tracker for everyone, one for a chosen
// player who may change it, one for the Directors, and one a category puts on
// every page, which has no row yet.
func keptRig(t *testing.T, kept map[string]bool) (*rig, *fakeDir, *shownObserver) {
	t.Helper()
	r := newRig(t)
	dir := r.svc.(*service).entities.(*fakeDir)
	dir.kept = kept
	o := &shownObserver{}
	r.svc.(*service).SetChangeObserver(o)
	for _, id := range []string{"all", "jo", "dm"} {
		r.addKind(t, Kind{ID: "k-" + id, Name: "Kind " + id, Shape: ShapeCount})
	}
	r.addKind(t, Kind{ID: "k-every", Name: "Every", Shape: ShapeCount, EveryTypeID: typeHero})
	r.addKind(t, Kind{ID: "k-brew", Name: "Brew", Shape: ShapeCount, Owner: brew + "tracker:a"})
	r.addTracker(t, Tracker{ID: "t-all", KindID: "k-all", Name: "All"})
	r.addTracker(t, Tracker{ID: "t-jo", KindID: "k-jo", Name: "Jo's", Visibility: SeePlayers, Players: []Player{{UserID: player.UserID, CanChange: true}}})
	r.addTracker(t, Tracker{ID: "t-dm", KindID: "k-dm", Name: "Hidden", Visibility: SeeDirectors})
	r.addTracker(t, Tracker{ID: "t-brew", KindID: "k-brew", Name: "Brewed"})
	return r, dir, o
}

const brew = "homebrew:r1:"

func namesIn(ts []TrackerView) string {
	var out []string
	for _, t := range ts {
		n := t.Name
		if t.LayoutKeeps {
			n += "*"
		}
		out = append(out, n)
	}
	return strings.Join(out, ",")
}

// Every door a player reads trackers through: the page's address, a recipe's,
// the campaign board and the home's clocks. A kept tracker reaches none, and a
// Director gets all of them, those players miss marked.
func TestKeptLayout_Reads(t *testing.T) {
	all := map[string]bool{pageA: true}
	own := map[string]bool{pageA + "|" + brew + "tracker:a": true}
	doors := map[string]func(*rig, Viewer) (string, error){
		"page": func(r *rig, v Viewer) (string, error) {
			pv, err := r.svc.Page(context.Background(), cmp, pageA, v)
			if err != nil {
				return "", err
			}
			return namesIn(pv.Trackers), nil
		},
		"recipe": func(r *rig, v Viewer) (string, error) {
			pv, err := r.svc.OwnedPage(context.Background(), cmp, pageA, brew, v)
			if err != nil {
				return "", err
			}
			return namesIn(pv.Trackers), nil
		},
		"board": func(r *rig, v Viewer) (string, error) {
			b, err := r.svc.Board(context.Background(), cmp, v)
			if err != nil || len(b) == 0 {
				return "", err
			}
			return namesIn(b[0].Trackers), nil
		},
		"clocks": func(r *rig, v Viewer) (string, error) {
			list, err := r.svc.Shared(context.Background(), cmp, v)
			var ts []TrackerView
			for _, s := range list {
				ts = append(ts, TrackerView{Name: s.Name, LayoutKeeps: s.LayoutKeeps})
			}
			return namesIn(ts), err
		},
	}
	for _, tt := range []struct {
		door     string
		kept     map[string]bool
		player   string
		director string
	}{
		{"page", nil, "All,Brewed,Jo's,Every", "All,Brewed,Hidden,Jo's,Every"},
		{"page", all, "", "All*,Brewed*,Hidden,Jo's*,Every*"},
		{"page", own, "All,Jo's,Every", "All,Brewed*,Hidden,Jo's,Every"},
		{"board", nil, "All,Brewed,Jo's,Every", "All,Brewed,Hidden,Jo's,Every"},
		{"board", all, "", "All*,Brewed*,Hidden,Jo's*,Every*"},
		{"recipe", nil, "Brewed", "Brewed"},
		{"recipe", own, "", "Brewed*"},
		{"clocks", nil, "All,Brewed", "All,Brewed"},
		{"clocks", all, "", "All*,Brewed*"},
	} {
		r, _, _ := keptRig(t, tt.kept)
		for who, want := range map[*Viewer]string{&player: tt.player, &dm: tt.director} {
			got, err := doors[tt.door](r, *who)
			if err != nil || !sameNames(got, want) {
				t.Errorf("%s, kept %v, director %v: %q %v, want %q", tt.door, tt.kept, who.Director, got, err, want)
			}
		}
	}
}

func sameNames(a, b string) bool {
	count := map[string]int{}
	for _, n := range strings.Split(a, ",") {
		count[n]++
	}
	for _, n := range strings.Split(b, ",") {
		count[n]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}

// A chosen player who may change a tracker can't while the layout keeps it,
// and is told it isn't there; the Director still can.
func TestKeptLayout_Log(t *testing.T) {
	r, dir, _ := keptRig(t, map[string]bool{pageA: true})
	in := LogInput{TrackerID: "t-jo", Op: OpAdd, Amount: 1}
	if _, err := r.svc.Log(context.Background(), cmp, pageA, player, in); code(err) != 404 {
		t.Errorf("a kept tracker answered a player: %v", err)
	}
	tv, err := r.svc.Log(context.Background(), cmp, pageA, dm, in)
	if err != nil || !tv.LayoutKeeps || tv.Value != 1 {
		t.Errorf("the Director's change: %+v %v", tv, err)
	}
	dir.kept = nil
	if tv, err := r.svc.Log(context.Background(), cmp, pageA, player, in); err != nil || tv.Value != 2 || tv.LayoutKeeps {
		t.Errorf("shown again: %+v %v", tv, err)
	}
}

// The live message: players' screens hear of a change only when they are
// shown the tracker.
func TestKeptLayout_LiveMessage(t *testing.T) {
	for _, kept := range []bool{false, true} {
		r, dir, o := keptRig(t, map[string]bool{pageA: kept})
		for _, id := range []string{"t-all", "t-jo", "t-dm"} {
			if _, err := r.svc.Log(context.Background(), cmp, pageA, dm, LogInput{TrackerID: id, Op: OpAdd, Amount: 1}); err != nil {
				t.Fatal(err)
			}
		}
		if want := map[bool]int{false: 2, true: 0}[kept]; len(o.got) != want {
			t.Errorf("kept %v: players told %d times, want %d: %+v", kept, len(o.got), want, o.got)
		}
		dir.keptErr = errors.New("down")
		before := len(o.got)
		r.svc.(*service).touched(context.Background(), cmp, Tracker{ID: "t-all", KindID: "k-all", EntityID: pageA, Visibility: SeeEveryone})
		if len(o.got) != before {
			t.Error("an unreadable layout was announced to players")
		}
	}
}

// A layout that can't be read shows a player nothing rather than a guess.
func TestKeptLayout_Unreadable(t *testing.T) {
	r, dir, _ := keptRig(t, nil)
	dir.keptErr = errors.New("down")
	if pv, err := r.svc.Page(context.Background(), cmp, pageA, player); err == nil {
		t.Errorf("answered %+v", pv)
	}
}

// The home's clocks draw a kept tracker for the Director alone, with the line
// that says why, and never while viewing as a player.
func TestBuildWorldClocks_Kept(t *testing.T) {
	list := []SharedTracker{{Name: "Flood"}, {Name: "Doom", LayoutKeeps: true}}
	if v := buildWorldClocks("c1", list, false); len(v.Rings) != 1 || v.Rings[0].Name != "Flood" {
		t.Errorf("players are drawn %+v", v.Rings)
	}
	v := buildWorldClocks("c1", list, true)
	if len(v.Rings) != 2 || v.Rings[0].Kept != "" || v.Rings[1].Kept != keptByLayout {
		t.Errorf("the Director is drawn %+v", v.Rings)
	}
	var b strings.Builder
	if err := worldClocksBlock(v).Render(context.Background(), &b); err != nil || !strings.Contains(b.String(), "layout keeps it") {
		t.Errorf("%v: %s", err, b.String())
	}
}
