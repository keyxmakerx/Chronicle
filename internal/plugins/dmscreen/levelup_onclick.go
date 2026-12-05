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

// luEvent is luCall for a handler that needs the event too (keys, and a
// click's detail to tell a keyboard press from a pointer).
func luEvent(fn string) string {
	return `(function(e,b){if(window.Chronicle&&Chronicle.dmsLevelUp)Chronicle.dmsLevelUp.` + fn + `(e,b);})(event,this)`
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

	// The audience picker and the group editor.
	luPickJS         = luEvent("pick")
	luPickKeyJS      = luEvent("pickKey")
	luListKeyJS      = luEvent("listKey")
	luNewGroupJS     = luCall("newGroupFromPicker")
	luEditGroupsJS   = luCall("editGroups")
	luGroupNewJS     = luCall("groupNew")
	luGroupsDoneJS   = luCall("groupsDone")
	luGroupSaveJS    = luCall("groupSave")
	luGroupCancelJS  = luCall("groupCancel")
	luGroupNameKeyJS = luEvent("groupNameKey")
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

// The waiting level-up rows: Allow posts straight away; Change only reveals
// the note field, and the note's own Send posts it. The note field's keys are
// its own, so a letter typed there never reaches a shortcut, and Escape folds
// the field away instead of tucking the whole screen.
const (
	luAllowJS = `(function(b){` +
		`if(b.disabled)return;b.disabled=true;` +
		`Chronicle.apiFetch(b.getAttribute('data-url'),{method:'POST'}).then(function(r){` +
		`if(r.ok){if(Chronicle.notify)Chronicle.notify('Level-up allowed.','success');return null;}` +
		`return r.json().catch(function(){return {};}).then(function(j){` +
		`if(Chronicle.notify)Chronicle.notify((j&&j.message)||'That could not be allowed. Try again.','error');});` +
		`}).catch(function(){if(Chronicle.notify)Chronicle.notify('That could not be allowed. Try again.','error');})` +
		`.then(function(){b.disabled=false;` + refreshScreen + `});` +
		`})(this)`

	luChangeJS = `(function(b){` +
		`var w=b.closest('[data-dms-lu-wait]'),n=w.querySelector('[data-dms-lu-note]'),open=n.hidden;` +
		`n.hidden=!open;b.setAttribute('aria-expanded',open?'true':'false');` +
		`if(open)n.querySelector('input').focus();` +
		`})(this)`

	// A redraw drops the field with its note, so it follows only a send that
	// worked or a row that is gone (404, 409); a failed send keeps what was typed.
	luChangeSendJS = `(function(b){` +
		`var n=b.closest('[data-dms-lu-note]'),i=n.querySelector('input'),t=i.value.trim();` +
		`if(!t){i.focus();return;}if(b.disabled)return;b.disabled=true;` +
		`var fail=function(m){if(Chronicle.notify)Chronicle.notify(m||'That could not be sent. Try again.','error');b.disabled=false;};` +
		`Chronicle.apiFetch(b.getAttribute('data-url'),{method:'POST',body:{note:t}}).then(function(r){` +
		`if(r.ok){if(Chronicle.notify)Chronicle.notify('Sent back to the player.','success');b.disabled=false;` + refreshScreen + `return null;}` +
		`return r.json().catch(function(){return {};}).then(function(j){` +
		`fail(j&&j.message);if(r.status===404||r.status===409){` + refreshScreen + `}});` +
		`}).catch(function(){fail();});` +
		`})(this)`

	luChangeCancelJS = `(function(b){` +
		`var w=b.closest('[data-dms-lu-wait]'),n=w.querySelector('[data-dms-lu-note]');` +
		`n.hidden=true;var c=w.querySelector('[aria-expanded]');c.setAttribute('aria-expanded','false');c.focus();` +
		`})(this)`

	luChangeKeyJS = `(function(e,i){` +
		`e.stopPropagation();` +
		`if(e.isComposing)return;` +
		`if(e.key==='Enter'){e.preventDefault();i.closest('[data-dms-lu-note]').querySelector('[data-url]').click();}` +
		`else if(e.key==='Escape'){e.preventDefault();i.closest('[data-dms-lu-note]').querySelector('button:last-child').click();}` +
		`})(event,this)`
)

func luAllowOnClick() templ.ComponentScript { return inlineHandler("dms_lu_allow", luAllowJS) }
func luChangeOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_change", luChangeJS)
}
func luChangeSendOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_change_send", luChangeSendJS)
}
func luChangeCancelOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_change_cancel", luChangeCancelJS)
}
func luChangeKeyOnEvent() templ.ComponentScript {
	return inlineHandler("dms_lu_change_key", luChangeKeyJS)
}

func luPickOnClick() templ.ComponentScript { return inlineHandler("dms_lu_pick", luPickJS) }
func luPickKeyOnEvent() templ.ComponentScript {
	return inlineHandler("dms_lu_pick_key", luPickKeyJS)
}
func luListKeyOnEvent() templ.ComponentScript {
	return inlineHandler("dms_lu_list_key", luListKeyJS)
}

// luKeepFocusJS cancels a press on the picker's footer buttons. Safari and
// Firefox never focus a pressed button, but Chromium does, which would take
// focus from the list and shut the picker before the click lands; a cancelled
// mousedown still lets the click through.
const luKeepFocusJS = `(function(e){e.preventDefault();})(event)`

func luKeepFocusOnEvent() templ.ComponentScript {
	return inlineHandler("dms_lu_keep_focus", luKeepFocusJS)
}
func luNewGroupOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_new_group", luNewGroupJS)
}
func luEditGroupsOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_edit_groups", luEditGroupsJS)
}
func luGroupNewOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_group_new", luGroupNewJS)
}
func luGroupsDoneOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_groups_done", luGroupsDoneJS)
}
func luGroupSaveOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_group_save", luGroupSaveJS)
}
func luGroupCancelOnClick() templ.ComponentScript {
	return inlineHandler("dms_lu_group_cancel", luGroupCancelJS)
}
func luGroupNameKeyOnEvent() templ.ComponentScript {
	return inlineHandler("dms_lu_group_name_key", luGroupNameKeyJS)
}
