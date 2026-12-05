package dmscreen

import "github.com/a-h/templ"

// The story page is a full page, but it is also reached by boosted
// navigation, so every control carries its own inline handler and calls the
// one helper in level_up_story.js (Chronicle.levelUpStory). With the helper
// missing a control does nothing rather than throw. Each reads everything it
// needs from its own escaped data attributes.

func lusCall(fn string) string {
	return `(function(b){if(window.Chronicle&&Chronicle.levelUpStory)Chronicle.levelUpStory.` + fn + `(b);})(this)`
}

func lusPickOnClick() templ.ComponentScript   { return inlineHandler("lus_pick", lusCall("pick")) }
func lusNextOnClick() templ.ComponentScript   { return inlineHandler("lus_next", lusCall("next")) }
func lusBackOnClick() templ.ComponentScript   { return inlineHandler("lus_back", lusCall("back")) }
func lusLaterOnClick() templ.ComponentScript  { return inlineHandler("lus_later", lusCall("later")) }
func lusFinishOnClick() templ.ComponentScript { return inlineHandler("lus_finish", lusCall("finish")) }
