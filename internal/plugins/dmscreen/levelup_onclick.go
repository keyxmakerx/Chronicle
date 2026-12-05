package dmscreen

import "github.com/a-h/templ"

// The level-up fold sits in a panel HTMX swaps on every refresh, so each
// control carries its own self-contained handler (see onclick_handlers.go)
// and calls the helper in dm_levelup.js, which owns the fold's behaviour and
// keeps its draft across a redraw. With the helper missing a control does
// nothing rather than throw. Every value a handler needs comes from the
// control's own escaped data attributes.

func luCall(fn string) string {
	return `(function(b){if(window.Chronicle&&Chronicle.dmsLevelUp)Chronicle.dmsLevelUp.` + fn + `(b);})(this)`
}

// luOpenHeroJS reads the hero to tick alone from the button's own attribute.
const luOpenHeroJS = `(function(b){if(window.Chronicle&&Chronicle.dmsLevelUp)Chronicle.dmsLevelUp.open(b,b.getAttribute('data-lu-open-hero'));})(this)`

var (
	luOpenJS   = luCall("open")
	luCloseJS  = luCall("close")
	luAddJS    = luCall("add")
	luRemoveJS = luCall("remove")
	luStartJS  = luCall("start")
	luTouchJS  = luCall("touch")
	luSetupJS  = luCall("setup")
	// luTakeBackJS reads the withdraw url from the button's own attribute.
	luTakeBackJS = luCall("takeBack")
)

func luOpenOnClick() templ.ComponentScript { return inlineHandler("dms_lu_open", luOpenJS) }
func luOpenHeroOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_open_hero", luOpenHeroJS)
}
func luCloseOnClick() templ.ComponentScript  { return inlineHandler("dms_lu_close", luCloseJS) }
func luAddOnClick() templ.ComponentScript    { return inlineHandler("dms_lu_add", luAddJS) }
func luRemoveOnClick() templ.ComponentScript { return inlineHandler("dms_lu_remove", luRemoveJS) }
func luStartOnClick() templ.ComponentScript  { return inlineHandler("dms_lu_start", luStartJS) }
func luTouchOnEvent() templ.ComponentScript  { return inlineHandler("dms_lu_touch", luTouchJS) }
func luSetupOnClick() templ.ComponentScript  { return inlineHandler("dms_lu_setup", luSetupJS) }
func luTakeBackOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_take_back", luTakeBackJS)
}
