package cutscenes

import (
	"fmt"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/a-h/templ"
)

// What the Director's pages draw. The pages are server rendered and every
// write is a plain form post (HTMX where it helps); the small script is only
// for Preview, which hands the checked scene to the engine.

type listPage struct {
	CampaignID string
	Scenes     []Scene
	Recent     []ShowingReport
	Now        time.Time
}

type editorPage struct {
	CampaignID string
	Scene      Scene
	New        bool
	Live       []Showing
	// Moments are the live showings holding on a moment, for the panel.
	Moments []LiveMoment
	Saved   bool
	Error   string
	// Foundry offers Preview in Foundry: the campaign uses the module.
	Foundry bool
}

func (p editorPage) base() string { return "/campaigns/" + p.CampaignID + "/cutscenes" }

// action is where the form posts: create for a new scene, else save.
func (p editorPage) action() string {
	if p.New {
		return p.base()
	}
	return p.base() + "/" + p.Scene.ID
}

func (p editorPage) title() string {
	if p.New {
		return "New scene"
	}
	return p.Scene.Name
}

type showSheet struct {
	CampaignID string
	Scene      Scene
	Rows       []AudienceRow
	Rewatch    string
	Picked     map[string]bool
	Error      string
}

func (s showSheet) rewatch() string {
	if s.Rewatch == "" {
		return DefaultRewatch
	}
	return s.Rewatch
}

// everyoneHere says whether "Everyone here" ticks a row: a player who has
// Chronicle or Foundry open. Directors, the asker among them, are left out:
// their screens are where the table is run from, and a Director's Foundry
// screen is the GM's. A Director still ticks themselves by hand to see it.
func everyoneHere(r AudienceRow) bool {
	return r.Place.Here() && !r.Director && !r.You
}

// anyHere is true when "Everyone here" has someone to pick.
func (s showSheet) anyHere() bool {
	for _, r := range s.Rows {
		if everyoneHere(r) {
			return true
		}
	}
	return false
}

// anyoneElse is true when the sheet lists someone besides the asker.
func (s showSheet) anyoneElse() bool {
	for _, r := range s.Rows {
		if !r.You {
			return true
		}
	}
	return false
}

// Element ids, one set per scene so the list page can hold a sheet and a live
// list under every row.
func sheetID(sceneID string) string { return "csw-sheet-" + sceneID }
func liveID(sceneID string) string  { return "csw-live-" + sceneID }

// recentRowID is a showing's row on the "Shown lately" list, apart from its
// row on a scene's live list.
func recentRowID(showingID string) string { return showingRowID(showingID) + "-recent" }
func showBtnID(sceneID string) string {
	return "csw-showbtn-" + sceneID
}
func showingRowID(showingID string) string { return "csw-showing-" + showingID }

// EngineSrc is where the cut scene engine is loaded from; the workshop script
// loads it the first time Preview is pressed.
const EngineSrc = "/static/js/cutscene_engine.js"

// ---- inline handlers ------------------------------------------------------
//
// Every control inside a fragment HTMX swaps in carries its own inline IIFE,
// never a templ script helper: a helper's <script> sibling is not reliably run
// on an innerHTML swap, so the button would call a function that does not
// exist. The bodies use single-quoted JS strings only and escape what they
// interpolate, because templ writes them into a double-quoted attribute.

func inline(name, body string) templ.ComponentScript {
	return templ.ComponentScript{Name: name, Call: body}
}

func jsStr(s string) string { return "'" + template.JSEscapeString(s) + "'" }

// everyoneHereOnClick ticks everyone the sheet marks as here; it leaves
// anyone already ticked as they are.
func everyoneHereOnClick() templ.ComponentScript {
	return inline("cswEveryoneHere", `(function(b){var f=b.closest('form');if(!f){return;}f.querySelectorAll('input[name=to][data-here=y]').forEach(function(i){i.checked=true;});})(this)`)
}

// closeSheetBody empties the sheet's host and gives focus back to the button
// that opened it.
func closeSheetBody(sceneID string) string {
	return fmt.Sprintf(`var h=document.getElementById(%s);if(h){h.innerHTML='';}var o=document.getElementById(%s);if(o){o.focus();}`,
		jsStr(sheetID(sceneID)), jsStr(showBtnID(sceneID)))
}

func closeSheetOnClick(sceneID string) templ.ComponentScript {
	return inline("cswCloseSheet", `(function(){`+closeSheetBody(sceneID)+`})()`)
}

// sheetKeyDown closes the sheet on Escape, as every open thing does.
func sheetKeyDown(sceneID string) templ.ComponentScript {
	return inline("cswSheetKey", `(function(e){if(e.key==='Escape'){e.stopPropagation();`+closeSheetBody(sceneID)+`}})(event)`)
}

// addRowOnClick copies the list's spare row from its template, up to max
// rows, and moves focus into the new row.
func addRowOnClick(listID, tplID string, max int) templ.ComponentScript {
	return inline("cswAddRow", fmt.Sprintf(`(function(){var l=document.getElementById(%s),t=document.getElementById(%s);if(!l||!t){return;}if(l.querySelectorAll('[data-csw-row]').length>=%d){return;}l.appendChild(t.content.cloneNode(true));var r=l.lastElementChild;var i=r&&r.querySelector('select,input');if(i){i.focus();}})()`,
		jsStr(listID), jsStr(tplID), max))
}

func removeRowOnClick() templ.ComponentScript {
	return inline("cswRemoveRow", `(function(b){var r=b.closest('[data-csw-row]');if(r){r.remove();}})(this)`)
}

// previewOnClick hands the form to the workshop script, which asks the
// server for the checked scene and plays it with the engine.
func previewOnClick() templ.ComponentScript {
	return inline("cswPreview", `(function(b){var w=window.ChronicleCutsceneWorkshop;if(w){w.preview(b);}})(this)`)
}

// foundryPreviewOnClick hands the form to the workshop script, which asks
// the server to play the checked scene on the Director's Foundry screen.
func foundryPreviewOnClick() templ.ComponentScript {
	return inline("cswFoundryPreview", `(function(b){var w=window.ChronicleCutsceneWorkshop;if(w){w.previewInFoundry(b);}})(this)`)
}

// endingOnChange shows the seconds-after field only for "By itself" and the
// wait field only for "When they tap".
func endingOnChange() templ.ComponentScript {
	return inline("cswEnding", `(function(b){var f=b.closest('form');if(!f){return;}var a=f.querySelector('[data-csw-after]');var w=f.querySelector('[data-csw-wait]');var on=f.querySelector('input[name=end_kind][value=auto]');if(a&&on){a.hidden=!on.checked;}if(w&&on){w.hidden=on.checked;}})(this)`)
}

// ovKindOnChange does the same for one layer on top: the eye, firelight and
// films have looks, and only an eye the settings that say what it is. One Look picker in the row
// stays on whatever the kind, so the posted looks line up (see overlayLook). A film
// takes its own time, so picking one fills in how long. A colour still at some kind's own default moves to the new
// kind's, so rain picked over an eye isn't green; a colour the Director
// chose stays.
func ovKindOnChange() templ.ComponentScript {
	return inline("cswOvKind", `(function(s){var d=`+defaultColorsJS()+`;var r=s.closest('[data-csw-row]');if(!r){return;}var eye=`+jsStr(OverlayEye)+`,film=`+jsStr(OverlayFilm)+`,mine={};mine[`+jsStr(OverlayFirelight)+`]=mine[film]=1;r.querySelectorAll('[data-csw-ov-look]').forEach(function(l){var k=l.getAttribute('data-csw-ov-look');l.hidden=s.value!==k;l.querySelector('select').disabled=mine[k]?s.value!==k:!!mine[s.value];});var b=r.querySelector('[data-csw-ov-builds]'),n=b&&b.querySelector('input');if(n){var was=b.hidden;b.hidden=s.value===film;if(b.hidden){n.value=r.querySelector('[data-csw-ov-look='+film+'] option:checked').getAttribute('data-secs');}else if(was){n.value=`+num(DefaultSeconds)+`;}}r.querySelectorAll('[data-csw-ov-eye]').forEach(function(l){l.hidden=s.value!==eye;});r.querySelectorAll('[data-csw-ov-other]').forEach(function(l){l.hidden=s.value===eye;});var c=r.querySelector('[data-csw-ov-color]');if(c){c.hidden=s.value===film||s.value===`+jsStr(OverlayLetterbox)+`;var i=c.querySelector('input');if(i&&d[s.value]){var v=i.value.toLowerCase(),own=false;for(var k in d){if(d[k]===v){own=true;}}r.querySelectorAll('option[data-color]').forEach(function(e){if(e.getAttribute('data-color')===v){own=true;}});if(own){var e=s.value===eye&&r.querySelector('option[data-color]:checked');i.value=e?e.getAttribute('data-color'):d[s.value];}}}})(this)`)
}

// ovLookOnChange fills in how long the picked film takes, for the timeline.
func ovLookOnChange() templ.ComponentScript {
	return inline("cswOvLook", `(function(s){var r=s.closest('[data-csw-row]'),n=r&&r.querySelector('[name=ov_seconds]'),v=s.selectedOptions[0].getAttribute('data-secs');if(n&&v){n.value=v;}})(this)`)
}

// filmSecs is how long a film takes, for its option; empty for other looks.
func filmSecs(kind, look string) string {
	if kind != OverlayFilm {
		return ""
	}
	return num(Films[look].Seconds)
}

// ovEyeOnChange gives a layer the picked eye's own colours, power and
// sparks, unless the Director chose others: only a value still at the last
// eye's own moves. The picker carries that eye's own values.
func ovEyeOnChange() templ.ComponentScript {
	return inline("cswOvEye", `(function(s){var r=s.closest('[data-csw-row]'),n=s.selectedOptions[0];if(!r||!n){return;}['color','glow','power','sparks'].forEach(function(k){var f=r.querySelector('[name=ov_'+k+']'),v=n.getAttribute('data-'+k);if(f&&f.value.toLowerCase()===s.getAttribute('data-'+k)){f.value=v;}s.setAttribute('data-'+k,v);});})(this)`)
}

// defaultColorsJS writes DefaultColors as a JS object literal, in kind
// order so the page is the same on every render.
func defaultColorsJS() string {
	parts := make([]string, 0, len(OverlayKinds))
	for _, k := range OverlayKinds {
		if c, ok := DefaultColors[k.Key]; ok {
			parts = append(parts, jsStr(k.Key)+":"+jsStr(c))
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// wayChoices are the editor's ways to answer a moment, as the Director
// reads them: the value is the kinds it stores, space-separated.
func wayChoices() []Kind {
	return []Kind{
		{Key: WayWrite, Name: "They write it"},
		{Key: WayDirector, Name: "You answer it"},
		{Key: WayWrite + " " + WayDirector, Name: "They write it, or leave it to you"},
		{Key: WayRoll, Name: "Roll a test"},
	}
}

// waysOnChange shows a moment's roll fields only for "Roll a test".
func waysOnChange() templ.ComponentScript {
	return inline("cswWays", `(function(s){var r=s.closest('[data-csw-row]');var g=r&&r.querySelector('[data-csw-roll]');if(g){g.hidden=s.value!==`+jsStr(WayRoll)+`;}})(this)`)
}

// rollOf is a moment's roll for the editor's fields: the one it has, or the
// default a new roll starts from.
func rollOf(m Moment) Roll {
	if m.Roll != nil {
		r := *m.Roll
		for len(r.Lines) < RollTiers {
			r.Lines = append(r.Lines, "")
		}
		return r
	}
	return Roll{Test: RollTests[0].Key, Difficulty: "medium", Picks: PicksOwn, Lines: make([]string, RollTiers)}
}

// waysValue is a moment's ways as the editor's select value.
func waysValue(ws []Way) string {
	ks := make([]string, 0, len(ws))
	for _, w := range ws {
		ks = append(ks, w.Kind)
	}
	if len(ks) == 0 {
		return WayWrite
	}
	return strings.Join(ks, " ")
}

func afterValue(e Ending) string {
	if e.After != nil {
		return num(*e.After)
	}
	return num(DefaultAfter)
}

// waitValue is the tap ending's wait as the field shows it.
func waitValue(e Ending) string {
	if e.Wait != nil {
		return num(*e.Wait)
	}
	return num(DefaultWait)
}

func colorOr(c, def string) string {
	if colorPattern.MatchString(c) {
		return c
	}
	return def
}

// viewersOf is a showing's people for the live row.
func viewersOf(s Showing) string { return names(s.Viewers) }

// momentsID is the scene's live moments panel; pagesListID the page names a
// showing's answers can join.
func momentsID(sceneID string) string     { return "csw-moments-" + sceneID }
func pagesListID(showingID string) string { return "csw-pages-" + showingID }

// pageChoice is one entry of the page picker: what picking it fills in, and
// what the list shows.
type pageChoice struct{ Value, Label string }

// pageChoices offers each page by its name, or by its id where two pages
// share a name, so every page can be picked; the service takes either.
func pageChoices(pages []PageRef) []pageChoice {
	seen := map[string]int{}
	for _, p := range pages {
		seen[strings.ToLower(strings.TrimSpace(p.Name))]++
	}
	out := make([]pageChoice, 0, len(pages))
	for _, p := range pages {
		if seen[strings.ToLower(strings.TrimSpace(p.Name))] > 1 {
			out = append(out, pageChoice{Value: p.ID, Label: p.Name + " (one of several pages with this name)"})
			continue
		}
		out = append(out, pageChoice{Value: p.Name, Label: p.Name})
	}
	return out
}

// answerBy says who answered and how, in the panel.
func answerBy(a Answer) string {
	if a.Way == WayRoll {
		return rollRow(a)
	}
	if a.Way == WayDirector {
		return a.Name + " left it to you"
	}
	return a.Name + " wrote"
}

// rollRow says a roll in the panel: "Tyne · 14 · tier 2", with "· natural
// crit" on a natural 19 or 20.
func rollRow(a Answer) string {
	total, tier, crit, ok := ParseRollText(a.Text)
	if !ok {
		return a.Name + " rolled"
	}
	s := a.Name + " · " + strconv.Itoa(total) + " · tier " + strconv.Itoa(tier)
	if crit {
		s += " · natural crit"
	}
	return s
}

// Clock is a time on the scene's clock as the panel says it: 0:12, 1:05.
func Clock(secs float64) string {
	s := int(secs + 0.5)
	return strconv.Itoa(s/60) + ":" + fmt.Sprintf("%02d", s%60)
}
