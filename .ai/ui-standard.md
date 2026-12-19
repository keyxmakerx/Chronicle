# UI standard

How Chronicle looks and behaves, as the operator has decided it. Every UI
change is checked against this page; a change that departs from it needs a
signed mockup that says so. Tokens and helpers named here are the shared
pieces to reuse, not copy.

This is the **Material** look: things on screen behave like physical sheets
(they have an edge, sit at a height, cast a shadow from one light and move
only the way a real sheet could), and the page is as minimal as it needs to
be, not as minimal as possible. It grew from the Annals page look and is the
only look new work is designed in. Two older looks are still on parts of the
site and are replaced when a change touches them (under **Older looks**).

## How it should feel

Eight rules every screen is judged against.

- **Minimal as needed, not as possible.** Type, spacing and thin rules carry
  the structure. A box, edge or fill is there when it means something (a fact
  panel, a field, a selection, a tool, a sheet that lifts above the page), so
  a page is neither boxed all over nor bare. One colour, the campaign's
  accent, says where you are and what you can act on.
- **Everything is physical.** Every surface is a sheet with an edge and a
  height, lit from one light above. Every move has a physical reason: it
  shows where the thing was, where it goes, and what it slid over or out
  from under. A sheet that opens over content lies on top of it; it never
  shoves the content aside unless the content is making room on purpose.
- **It answers at once.** Every click or key shows a change within a tenth of
  a second: a press, a colour, a spinner.
- **Things come from somewhere and go back there.** A menu grows out of its
  button, a card peeks out of the name it describes, a linked page pulls out
  from under the block that holds the link, an editor slides out from behind
  the part it edits. Closing reverses the same path. Nothing pops into
  existence and then moves; only things that live at an edge, like the phone
  menu, slide in from that edge.
- **Weight matches what's at stake.** Browsing is light and quick. Powerful
  actions (entering Site admin, Publish, Delete, Send invites) press deeper
  and let go slower; nothing else gets the heavy press unless the owner picks
  Keystone buttons in Customize.
- **Nothing bounces, jumps or waits on show.** Motion slows to a stop, with
  no wobble or overshoot, nothing moves before its transition starts, and
  nothing runs past half a second unless it marks a big moment. Three signed
  exceptions: entering Site admin and the Customizer's layout tiles, which jiggle
  while the pointer is over their section (both under Motion), and a style
  kit's own opening and pointer response, which may settle or sway as its
  row under **Style kits** says.
- **Calm is always respected.** Under Calm nothing travels; under Off, or on
  a device set to reduce motion, things simply appear.
- **One look, many campaigns.** The frame is the same everywhere; a
  campaign's colour, pictures, heading face and style kit bring the
  character, and the owner's Customize choices go further (below).

## Two kinds of screen

Every screen is one of two kinds, and is designed in that kind's register.

- **Pages** are what people read: an entry's page, the campaign home, a
  category's list, the time line, a character's sheet, the Handbook. They use
  the quiet look under **Look**: no cards around prose or lists, headings in
  the campaign's heading face, hairline rules between rows, the accent on
  labels and "you are here". A new page block or package widget is drawn
  this way first and marks the shared block parts (under Customize) so every
  page look can style it.
- **Workshops** are where the owner arranges and configures: the
  Customizer, the calendar, map and book editors, settings, Site admin.
  They are framed tools on the theme tokens (`customize_shell.css` is the
  model: a bar that names where you are, "Everything" back to the wall,
  the part's name and its own tabs as index tabs, the work in the middle, an
  inspector on the right, one save bar). A workshop shows the page it changes as the real
  page, never an abstract grid or a form describing it.
- **Paper is an optional extra, mostly for players.** Every surface already
  behaves like a sheet (The material rules); paper is only the optional
  texture and colours: a look some in-world
  things can wear (hover cards, a character sheet, the Handbook) where a
  signed mockup gives it to them, never a default for a new feature and
  never a reason to restyle a tool. Where it exists it builds on the shared
  paper tokens and classes in `static/css/paper.css`, never its own colours,
  and moves with the same moves as everything else. The owner's Customize ›
  Depth sets how far paper lifts; Flat drops the tucked sheet behind it.
- **The tools are never paper**: both sidebars, the header, lists, the
  calendar grid, maps, game nights, settings, Customize, admin, dialogs and
  forms use the theme tokens.

### How an app page opens

Every app page (Maps, Timelines, Crafting, Armory, Characters, Calendars and
the rest) sits in `layouts.AppFrame`, one width and one left edge, and opens
with `layouts.AppOpening`, one component in two sizes. Empty for this viewer:
the app's name and a plain sentence written for them, with the one action
they can take, or none. With content: a single title line, the tools beside
it and the main action at its end. There is no box and no placeholder icon in
the empty size; the sentence is the empty state. Each app writes three
sentences (player, co-DM, owner) that say what will show there and who adds
it, never offer an action the reader can't take, and name the game master
with `GMTerm`. Owner tool pages sit in `layouts.ManageFrame`: one left edge and width, a quiet
"Campaign settings" above the title leading back to the desk, and a slot for the page's
actions.

### Where a reading page starts

Every title and first line on a reading page starts on the same left edge as
the app pages, like the text edge of a book. Reading text stops at its line
length (under **Look**); lists and tables may run to the frame's width; the
space to the right holds facts, pictures and the contents rail. Home, a page,
the lists, Search and Create page still start at different edges:
TODO(#2253).

## The material rules

How the physical idea turns into pixels. Each rule names what a real sheet
would do.

- **One light, from above.** Shadows fall straight down and a little
  forward, grow softer and wider the higher a sheet sits, and are tinted by
  the surface under them, never a grey blob or a sideways offset. A sheet
  lifted on hover casts the next level's shadow (`--elev-*`) and nothing
  else changes shape.
- **Sheets stack, they don't shove.** A pull-down, a peek, a hover card or a
  slip lies over the content below it, with its shadow on that content, and
  takes its space back when it closes. Content moves aside only when it is
  making room on purpose: a fold opening in a list, a docked panel, a row
  joining.
- **Pull-downs drape from what holds them.** A title's drawer, a "last seen"
  list or a widget's settings unrolls downward from the edge it hangs from,
  like a blind, over the page beneath; it rolls back up the same way.
- **Edges are a vocabulary, not a habit.** A page uses only these, each for
  its meaning:

  | Edge | Means | Used for |
  |---|---|---|
  | none | it is the page itself | prose, headings, lists of rows |
  | hairline rule | the next thing starts here | between rows, under a block heading |
  | full hairline edge | a sheet laid on the page | fact panels, pictures, a lifted card, menus, hover cards |
  | field edge | you can type here | text fields, pickers |
  | leading accent edge (2px) | selected, or where you are | a selected row, the current section |
  | leading amber edge (3px) | only the Director sees this | `data-dm-only` rows and blocks |
  | dashed edge | a place for something, not a thing yet | drop targets, an empty slot, "Add a widget" |

  A sheet that already lifts with a shadow needs no heavier edge than a
  hairline; two edges never stack on one thing.
- **Small by default, bigger on request.** A widget on a reading page opens
  at its smallest useful size (one line, a count, the latest item) and
  unfolds or pulls down for the rest; nothing is drawn at full size just
  because it can be. Design every list for one item, a few and many (hundreds),
  and show all three in its mockup.
- **Hit areas are generous.** Anything that answers to the pointer reacts
  over at least 32 by 32 pixels (44 on touch), even where the mark you see is
  smaller, such as a rail tick, a dot on a line or a spot on a picture.
- **Every open thing shows its way out.** A panel, drawer, pinned card or
  pull-down carries a visible close (or Done) control in the same place on
  each, as well as Escape; nobody has to guess where to click to leave.
- **Floating tools can be moved, pinned and resized, and step aside.** A
  tool that floats over the page (Jot notes, the dice tray, the AI helper on
  a reading page) can be dragged by its top edge, resized from its corner and
  pinned to a side, remembers where it was, and slides out of the way when
  something it would cover needs attention (a dialog, the part being
  edited), coming back after.
- **Long pages show their contents.** A page with several sections offers a
  contents rail or list that is easy to find without hunting (at the top or
  in the margin) and follows the reader.
- **Controls come in four weights, each for its place.** Like edges, a
  control's weight says what it is, and the lightest one that fits wins. What
  opens always grows out of what was clicked.

  | Weight | Looks like | For |
  |---|---|---|
  | Quiet word | text in the accent, no border, fill or shadow; underline on hover | revealing more inside reading content: "Show all 6", "why" |
  | Tab | small capitals with a hairline under them and up one side, like an index label; no fill, box or lift | a drawer or fold that hangs below it on that same side line, such as a title's pull-down |
  | Icon | a monochrome icon, no frame until hover | a margin, a rail, a row's end, or anywhere a word won't fit; always labelled for screen readers |
  | Button | border, fill, resting shadow | a real command ("Publish", "Add reason") or a value picker (a standing, "Sort by") |

  A fold or a reason can also open from the thing it belongs to (its name,
  its row, its heading) with no control at all. A full button is never the
  default way to reveal more, and one view never stacks several buttons where
  quiet words would do.
- **No emoji, anywhere.** Icons are monochrome Font Awesome; a symbol on
  screen is never an emoji, in templates, scripts or messages.

## What is on a page

- **Nothing is on a page by default except player characters.** Everything
  else (sub-pages, posts, backlinks, inventory, game-system panels, player
  notes, RSVP) is a widget the owner places in the layout or on the
  dashboard. A feature switch makes a widget *available*; it never draws
  one. `internal/plugins/entities/page_extras.go` is the pattern for moving
  an auto-drawn panel into a placed block without changing existing pages.
- **A card is one object.** Every screen draws a Card deck's card with
  `CardView` (`internal/plugins/decks/card.templ`) and `static/css/decks_card.css`:
  a tall plate with the words on its leaf, or a compact card, in the deck's
  border, finish and lettering. A card names its kind in words wherever the
  card is read (the compact card at row and open size, the leaf of a tall
  card) and in its accessible name at every size, and draws the kind's sign at
  every size, so no kind depends on colour alone. At the hand size neither
  card shows the kind's word: there is no room. Words never shrink: a smaller
  size shows fewer lines, never smaller type, and at about 92px (the hand)
  every frame thins and the corner mark goes. A face-down card is drawn from
  the deck's look alone and carries no card data. A name over a picture sits
  on a band at least 0.85 opaque.
- **One copy.** A panel that can be placed is never also drawn automatically,
  so placing it never shows it twice.
- **A switch is named for what you see**, and turns on one thing. Feature
  descriptions say what the owner gets, never a library or a protocol.
- **Two sidebars exist**: inside a campaign (`campaignNavTop`,
  `campaignNavCategories` in `internal/templates/layouts/nav.templ`) and
  outside one (`app.templ`). A navigation fix covers both. The owner's way
  into campaign management is a plain "Campaign settings" row of its own
  (`campaignNavManage`) fixed at the foot, above Site admin and outside every
  scroller, under a hairline; "1 needs you" sits at its right in the accent
  colour, and folded to icons it is its icon with a dot.
- **Site admin is its own place, the control room.** On an admin page a site
  admin's sidebar is the admin menu (`AdminSidebarNav`), under a "Site admin"
  band, with "Back to Chronicle" returning to the page they came from and
  "Leave Site admin" doing the same from the top bar. Admin pages are always
  dark, on a deeper blue-black with red as the accent (`html[data-site-admin]`
  in `input.css`), so they never pass for the everyday site; labels and
  figures are set in mono. A status strip runs along the foot of every admin
  page (`AdminStatusStrip`): the site is live, sessions signed in, the last
  backup's age, and that every change is on the record in Admin activity.
  Everywhere else the only trace is the Site admin row at the very bottom of
  both sidebars (`SiteAdminEntry`, the tools icon `SiteAdminIcon`): a dark
  plate edged in admin red with a red icon, whose hover brightens the edge
  rather than the everyday glow; its icon alone when the menu is folded.
- **The table is one tap away.** Every campaign page has one Table button, a
  monochrome d20 icon among the header's icons. It opens a drawer of three
  leaves, like a DM screen; each leaf picks its own section, and the arrangement is remembered for each
  person. The drawer is Material surfaces, never paper. A roll arrives as a
  slim island that slides out from behind the Table button and back, styled by
  the style kit; clicking it, or a row of the roll log, drapes the roll's
  details down from it. The drawer and those details are pull-downs, so a
  click off them closes them as well as their close, Escape and the Table
  button, losing nothing: a half-typed roll is still there next time. T
  opens the table and R the rolls, never while typing; each person has quick
  2D dice. The Handbook's Rules ribbon and its
  P key stay as they are. The Table shows Rolls, Tonight and My dice, and
  Hand when the Card decks add-on is on (a player's cards; a bell notice opens
  it with `?table=hand`); Rules,
  Conditions, Party and Notes leaves are TODO(#1475). On a phone (under 640
  wide, or a touch screen under 900) the same drawer is a sheet on the bottom
  edge and the header button is gone: Resting is a 38 px line with the last
  roll, Lifted is the dice and the roll field at about 60% of the screen, Full
  is the leaves under the header, every section a tab. A tap lifts one height, a drag follows the
  finger, a roll changes the line and never lifts it, and the page keeps room
  for the line. It moves by transform only; Calm fades between heights.
  With Card decks on, a Director's Table count also holds the cards whose
  moment has come, and a deck set to slide the notice in drapes it from the Table
  button (the top of the sheet on a phone) without taking focus. It stays until
  the Director answers it or closes it, and closing it keeps the count: the
  moment is still waiting, and the drawer's first line, Waiting on you, brings it back.
- **Who sees what follows one check.** DM-only content is visible to everyone
  who can write it: the owner and members with DM access
  (`CampaignContext.VisibilityRole()` to see it, `CanAuthorDmOnly()` to write
  it), never `MemberRole` compared to `RoleOwner`. It is marked with the
  Director's amber (under Look) wherever it is drawn, so the owner always
  knows what players won't see.

## Lists an owner edits

Every list a DM edits (calendar months, weather kinds, shop stock, sidebar
rows, tags, quests, tables) has **add, rename, remove with a confirm, and
reorder**. Lists are built for hundreds of rows: search or filter, paging or
folding, counts in a pill sized to its number. A long list opens a row in a
peek beside it (the list stays, the arrow keys move the peek) rather than
leaving the list for another page.

## Editing

- **Two names, two jobs.** The **page editor** is where you write a page's
  words. **The Customizer** is where you place widgets and arrange pages:
  a category's home, the campaign home and its versions for each role, and
  the campaign's look. Screens, buttons and docs use these two names and
  never call one by the other's.
- **Edit on the real page.** An owner changes a page, a layout or a home
  page where it is drawn, as players will see it; empty widgets fill with
  content marked "Example". A workshop's preview is the real page's own
  markup, made inert, never a sketch of it.
- **An editable part says so at rest, three ways.** While editing is on,
  each editable part has a pen beside its heading, an icon with no word, so
  it is findable without hovering, on touch and with the keyboard; hover and
  focus then outline the part with an accent hairline; and E (or the E in the
  editing hint) outlines every editable part on the page at once until
  pressed again. Hover alone is never the only way to discover it.
- **A part opens where it stands.** Its pen, or a click on the part, opens
  it: the pen becomes its tick in the same spot, its values become fields in
  place with no fill, only a line under them that turns the accent on focus
  (a title's own rule is its writing line), and what has no room drapes on a
  sheet below it, over the page. Esc closes the open thing first, then leaves
  editing. Each field saves as it is typed, and the page says Saving… then
  Saved.
- **A setting may be a sentence with its value as the blank.** A rule such
  as how a deck behaves reads as a sentence ("After it is used it goes ..."),
  and its value is a dashed-underline blank (`.dw-blank`) that opens its own
  choices, so the setting is read in words, not found in a form.
- **An editor never covers what it edits.** It opens from the part (a
  popover for a few fields, a panel docked beside the page for a long form)
  and moves aside rather than sit on the part. A small part may edit in
  place; a part too big for that opens the docked panel.
- **One clear editing state.** When editing is on, the page says so (the
  edge in the campaign colour, Done where Edit page was) and nothing else
  about the page changes.
- **Arranging saves as one draft; a single choice saves at once.** Moving,
  adding and resizing many things (Customize, a page layout) collects into
  one draft with the save bar (`customize_shell.js`): what is waiting, Undo,
  Redo, Discard, Save changes, and Ctrl+Z, Ctrl+Shift+Z and Ctrl+Y. A single
  pick elsewhere (a field, a switch, a value on Campaign settings that changes
  where it stands) saves the moment it is made and confirms in place.
- **Find with "/".** A workshop with many settings has Find: "/" outside a
  text field, or the Find button, opens it, and it jumps to the setting by
  name. One field serves them all (`static/js/find_palette.js`, styled by
  `find_palette.css`); the Customizer and the owner's Campaign settings pages each hand it
  their own list, and that list is built on the server for the owner and
  leaves out any tool the campaign switched off.
- **Single-key shortcuts never take a typed letter.** A shortcut with no
  Ctrl, Cmd or Alt (E, "/", ?) does nothing while focus is in a text field,
  a text area, a select or anything editable (`isContentEditable`), and
  never calls `preventDefault` there, so the letter is typed. It works only
  in its own view (the page being edited, the open workshop), never on keys
  pressed anywhere else on the page. Each one also has a button, so the
  shortcut is never the only way. A surface that covers the whole window (the
  hero creator's stage look) sets `data-full-surface` on `<html>` while it is
  open and removes it when it closes; a page-wide single-key shortcut that opens
  something (the Table's T and R, the journal's "/") does nothing while it is
  set, so nothing opens where it cannot be seen. A shortcut's own widget reads
  the attribute; the surface never reaches into the widget.
- **Preview who and where.** A workshop that changes what people see offers
  Phone, Tablet and Computer, and "A player", so the owner sees what each
  gets before saving.
- **The AI helper never moves or covers the work.** In a workshop it docks
  beside the page, narrowing it; on a reading page or a sheet it is a
  floating tool (under The material rules) that sits beside the part it is
  helping with and can be moved, pinned or closed. It never slides in over
  the sheet it is working on.

## Opening and closing

- **Panels open on click and close only on purpose**: their visible close
  button, Escape, or a click on what opened them. A stray click elsewhere never
  closes a panel you are working in. A small menu or picker (a dropdown, a
  blank's list) closes on a click off it, losing nothing. A paper pulled out
  beside a character sheet that is only read also closes on a click on a bare
  part of the sheet or the page around it; one showing a field to fill, or
  holding an unsaved choice, closes on purpose alone. A browse-only sheet
  with nothing to lose, the Store and the brochure, also closes on a click on the dimmed page
  around it, unless something is being typed in it.
- **Hover is for a peek**: a preview of who or what, appearing where the
  pointer is (the sidebar peek, availability bars). A click then opens the
  full panel. Hover never opens something you act in.
- **Content previews use the one hover card**, `Chronicle.hovercard`
  (`static/js/hovercard.js`): linked pages, rule words, and any package widget
  preview. A caller describes the content; the card owns behaviour and look,
  so no feature draws its own tooltip. It opens after the pointer rests
  250 ms and stays while the pointer is on it; keyboard focus opens it and
  Escape closes it, returning focus; one card at a time, kept inside the
  window. A click on a link still follows it; on touch, a long press on a
  link to a page in a page's text opens the card pinned, and the phone's own
  link menu stays shut on that link. The card offers Open page, Read it below
  (the page peek), Open in new tab and Copy link. A click on a rule word pins
  the card with a close button.
- **The hover card's look is the owner's choice** (Customize › Hover cards:
  Paper, Plain, Night, Compact; Paper by default). Paper stays paper in dark
  mode, and its tokens and classes (`static/css/paper.css`) are the shared
  paper look for every paper-styled page.
- **The popup on a time line is the owner's choice** (Customize › Hover
  cards › Popups on time lines): the classic hover card, or the fading
  corner, which has no box. Its corner sits on the event's bead on a short
  stem, an edge in the campaign colour runs up the side and along the
  bottom, each fading from the corner, over a background solid behind the
  text that feathers out; it flips to the bead's left near the right edge.
  New campaigns start on the fading corner. It reaches the page as
  `data-cz-tlpop="corner"` on `<html>`, read by `page_timeline.js` (through
  the hover card's `corner` option) and `timeline_river.js` (its peek).
  In a style kit, the line under a page's title and both popups are drawn
  in the kit (signed in the time line mockup,
  https://claude.ai/artifact/9VLxhJvNYDooSeaByKfxt6): the classic card
  becomes a small box with the kit's edge and shadow, and the corner takes
  the kit's radius, edge and fill. Every other hover card keeps its look.
- **The character sheet style is the owner's choice** (Customize › Character
  sheets; Modern by default). The choice reaches the page as `data-cz-sheet`
  on `<html>`, which `static/css/sheet_styles.css` and `sheet_motion.js` read.
- **The hero builder's look is the owner's choice** (Customize › Character
  sheets › Hero builder look; Plain by default, or Paper or Ornate). The
  choice reaches the builder as `data-skin` on its own mount, not on `<html>`.
  Light and dark still follow the site theme.
- **A rulebook always wears its game system's look.** Its colours, `look`
  and fonts come from the book, and Customize has no setting that changes
  them. The book editor's own panels always use the standard dark colours, so
  they stay readable whatever the book's theme; only its live page takes the
  book's.
- **A widget that points at the rulebook shows the page where the reader
  is**, torn out of the book along its binding edge and wearing the book's
  look (signed on Sign-offs, "Reading a rule without going into the book",
  option A). Home's House rules block is the first: a rule opens to its
  chapter's page, the chapter's other pages turn inside it, and one quiet
  link opens the whole book there. On a computer, resting on the rule first
  shows a preview in the hover card. Only the torn page is paper.
- **Side panels stay beside the page.** The page peek
  (`static/js/peek_panel.js`) opens a linked page read-only in one side panel
  (a bottom sheet on a phone) on Shift-click, Shift+Enter or the peek icon
  beside a link, so two pages can be read together. A list's row peek, the
  AI helper and a docked editor work the same way: beside the page, closed by
  their close button or Escape.
- **Pages open beside on demand, when there is room.** Alt-click (Option on
  a Mac), Alt+Enter on a focused link, or the beside icon on a row that lists
  pages opens that campaign page, in full and editable, beside the one it
  came from (`static/js/beside.js`, signed in
  https://claude.ai/artifact/X6xdSywKG7Ma8xwD4S1FvE). Ctrl-click stays the
  browser's new tab. Every page on screen gets an equal share of at least
  740px, up to four; with no room for a second, Alt-click opens the page in
  place and the beside icon is hidden. Opening from a page replaces the
  panes after it; a full screen folds the oldest behind an Earlier link.
  Holding Alt a moment over a link outlines where it will open, with its
  name inside, fainter while the pointer is over the outline (signed in
  https://claude.ai/artifact/UPXfATkmFE6f9PTbRskcLy, option C).
  A pane is the page itself in a frame the server draws without the sidebar
  and header (`layouts.IsPane`); only Chronicle's own pages may frame it
  (`middleware.SecurityHeaders`).
- **Chronicle never scales itself; the browser's zoom does.** Pop-ups, hover
  cards, menus and drags place themselves by screen position, which a page
  that zooms itself breaks. On a 4K-class screen at normal zoom (3000 CSS
  pixels or wider) one tip in the lower right says to press Ctrl and +
  (`static/js/wide_tip.js`, signed in
  https://claude.ai/artifact/Bsy3mBQUUcQn6QWKEF9SHP, option A); either
  answer hides it for good.
- **Panels open with an animation inside their own widget**: they grow out
  of, or slide from behind, the thing clicked, never in from the window edge.
- **Leaving unsaved changes warns first.** Register edits with
  `Chronicle.markDirty(id)` / `markClean(id)` (`static/js/boot.js`); a
  closing panel or a page change checks `Chronicle.isDirty()`. A small box
  asks in place with the shared slip (`Chronicle.askSlip`,
  `static/js/theme.js`): it slides out from under the box's foot, says
  what would be thrown away, and offers Keep editing beside a red button
  that names the loss. The box never shakes and never closes behind you.
- **Big editors pop out** over the page, as the calendar editor does, rather
  than living as a long form in a settings tab.
- **Actions that change a lot ask first** (downtime, removals, resets). A
  removal says what goes and whether Trash can bring it back.

## Motion

Every animation is one of ten moves. Each has a Calm version that fades in
place, and Off shows the end state.

| Move | Used for | Full | Calm |
|---|---|---|---|
| Peek | hover cards, the sidebar peek, availability bars | fade and a 4px rise, `--dur-micro`, `--ease-out` | fade only |
| Grow | menus, pickers, dialogs, pop-out editors, out of the thing clicked | scale from the clicked edge, `--dur-standard`, `--ease-out` | fade only |
| Fold | sections, rows that join or leave a list | to the content's real height, pushing what follows down, `--dur-standard` in, `--dur-micro` + 40ms out | opens at once |
| Drape | pull-downs: a title's drawer, a widget's longer list or settings | unrolls down from the edge it hangs from, over the page with its shadow, nothing below moves; rolls back up, `--dur-standard`, `--ease-out` | fade only |
| Slide-out | sheet tabs, creator steps, slips, an editor from behind its part | out from behind its surface, then in front of it, `--dur-slide`, `--ease-slide` | appears in place with a fade |
| Pull | following a connection, opening a list row's peek | the new content slides out from under the block that holds the link while the old stays and dims, `--dur-slide` × 1.22, `--ease-slide` | fade only |
| Page turn | the Handbook only | a turn with a soft crease, `--dur-turn`, `--ease-turn` | the new spread fades in |
| Settle | a step of a form or a new view that shows where it came from | fade and a 6px rise, `--dur-large`, `--ease-out` | fade only |
| Glow | something new or something you came from | an accent glow that fades over about 1.2s | the same |
| Bloom | a level-up's pill growing into its story, the one use | the story's dark opens out of the pill to the whole window while the player's picture travels to the title, `--dur-bloom` (360ms, the slide timing), `--ease-bloom` (`--ease-slide`) | the story fades in |

- **A level-up arrives from the player's own picture** (Bloom, signed with the
  level-up arrival mockup, option D; `static/js/widgets/levelup_arrival.js`).
  A ring draws round the picture in the top bar over about 900ms and Glows,
  a small number appears on it, and a pill, "Level 4 · Tap to open", Slides
  out beside it over `--dur-large` once the player has gone two seconds without
  a keystroke. Tapping grows the pill into the story (Bloom) and the picture
  travels into the story's title. It never opens by itself and never takes the
  cursor, focus or a key. "Later" puts the pill away for the session and leaves
  the card on the hero's page. Calm shows the ring whole and fades the pill and
  the story; Off and a device asking for reduced motion show the end states and
  go straight to the story. Bloom is signed for this arrival alone; another
  surface growing from a pill needs its own sign-off. The pill comes out
  beside the picture rather than from behind it, because the top bar owns the
  picture's layer.
- **Slide-out means from behind, then in front.** The moving surface starts
  hidden behind its source, slides clear of it, then comes forward, quick but
  never a snap. A surface that appears first and slides afterwards is wrong.
- **Site admin rises in and falls away**, the one bounce in Chronicle.
  After the Site admin row, the whole admin page comes up from the bottom of
  the screen over the page you were on, gathering a little speed, and
  bounces off the top three times, each smaller, over `--dur-arrive`; the
  band's accent rule draws across as it lands. "Back to Chronicle" lets the
  admin page fall away down the screen over `--dur-leave`, and the page you
  came from is underneath. Both are cross-document view transitions, asked
  for only by those two clicks (`static/js/site_admin.js`) and by the next
  page before it paints (`static/js/site_admin_reveal.js`,
  `html[data-admin-vt]`); a browser without them shows the admin page rising
  by itself on the way in, and on the way out the page you return to opens
  under a sheet in the control room's colour that falls away, so the page
  is underneath and never a blank colour. The row presses
  deeper and lets go slower than other menu rows. Moving between admin
  pages plays nothing; Calm fades, and Off plays nothing.
- **Annals: following a connection pulls the page out from under it.**
  Under the Annals page look, a click on a link in the connections block
  leaves the page being read where it is, scroll included, and dims it, while
  the linked page slides out from under the block, from the side the block
  sits on, over `--dur-slide` × 1.22 with `--ease-slide`. The block stays,
  opaque, casting a shadow onto the page beneath, and swaps its links in
  place: links both pages share move, links only the old page had fold away,
  and the new page's own links fold in with a glow, the page you came from in
  the accent. Following the link back to the page the last pull came from
  slides the page back under. It is a same-document view transition around
  the usual boosted swap of `#main-content` (`static/js/annals_pull.js`,
  `html[data-annals-mode]`); the scroll resets only after the old page is
  captured, so nothing jumps before the move. Calm fades; Off, reduced
  motion, unsaved changes, a modified click and a browser without view
  transitions keep the ordinary page load. The browser's Back button is the
  ordinary history restore and plays nothing.
- **Campaign settings values that open a page are links; nothing travels.**
  Pressing one is an ordinary page load or boosted swap, and so is the
  "Campaign settings" word above a tool's title. A tool page's own figures
  beside its title are drawn by the server (`ManageFrame`'s `Line`).
- **The title's rule draws on arrival.** Under Annals the accent rule under
  a page title draws from the left over `--dur-large`, after 120ms, under
  full motion only.
- **A creature's pictures settle into its hover card.** A card with both art
  and a token (`badge`) opens with the art easing from slightly close into its
  frame over 320 ms, `--ease-out`, and the token popping onto the corner
  140 ms later over 260 ms with a small overshoot. Calm and Off show both
  still while the card fades.
- **The hero builder has three moves of its own**, signed with its design:
  the **flight** (a chosen card's name flies into its chip or rail row, which
  glows), the **deal** (a step's cards come in one after another, as a hand is
  dealt) and a **small settle** (a step's content fades and rises a few
  pixels). Calm keeps only the fades, a slide a seventh the size, at most
  180ms; Off and a device asking for reduced motion play none of them and
  mark a change with a colour cue (`internal/plugins/entities/static/js/hero_creator.js`).
- **How much motion is one attribute**: `html[data-motion]` is `calm` or `off`
  (absent means full), from `MotionLevel` in
  `internal/templates/layouts/appearance.go`. A device asking for reduced
  motion is always Off (the first-paint script in `base.templ`); the owner's
  "Calmer for everyone" (`data-cz-reduce`) makes the campaign Calm; a person's
  My view choice can lower that to Calm or Off, never raise it. Calm and Off
  both also write `data-view-motion="calm"`, the "wants less motion" flag
  older scripts read. After a change on the page, `Chronicle.syncMotion()`
  (`static/js/theme.js`) works it out again.
- **Calm is enforced in `input.css`**: under Calm only fades and colour
  changes transition, and keyframe animations jump to their end, so a move
  built from `opacity` plus `transform` becomes its Calm version by itself.
  Script-driven motion checks `data-motion` (or the older flags) and does the
  same.
- **The calendar's month rolls as one strip.** One step forward moves the
  weeks up and one back moves them down over 260 ms (scaled by Motion speed),
  `--ease-slide`, transform and opacity only: the earlier month sits above the
  later one, a week row both share is drawn once and travels, and the leaving
  month fades as the arriving one does. A key, a jump of more than one month
  and Off swap at once; Calm cross-fades in place.
- **A day's card follows the next press.** An open card moves to another
  day pressed with the mouse in 200 ms (`--ease-slide`, transform only) and
  its words fade in; with the arrow keys it moves at once; Calm cross-fades.
  A card holding a form, a card mid-move, a phone's sheet and Edit mode close
  and open as before. The fold plays 1.65 times quicker than it was drawn.
- **Folds measure their content.** A fold, roll or unfurl animates to the
  content's real height (measure `scrollHeight`, animate, then release to
  `auto`), so it never clips, jumps, or expands after a cut-off frame. No
  fixed `max-height` guesses.
- **A move is captured before anything changes.** A view transition takes
  its picture of the old state before the page scrolls, swaps or reflows, so
  nothing jumps somewhere else first.
- **Nothing flickers on the way.** A press never blanks, flashes or redraws
  a part before its move starts; what stays on screen stays drawn.
- **Things that move together move as one.** Several parts moving on one
  screen share a direction and a timing and read as a single move. A
  sequence runs one way (the door opens, the lights come on, the shop
  shows) and never goes back and forth.
- **A control points the way its move goes.** The calendar's month strip
  rolls up and down, so its arrows point up and down.
- **Looping animations rest when the person steps away.** Every loop takes
  its clock from `window.MotionRest` (`static/js/motion_rest.js`) and stops
  requesting frames once `still()`. One-shot transitions don't need it.
- **The Customizer's layout tiles jiggle while you are over them.** In the
  Customizer's page layout, tiles rock by a fraction of a degree only while the pointer is
  over their section, so the loop rests the moment the person moves away; the
  tile under the pointer, a selected tile and a dragged one hold still. Calm,
  Off and reduced motion turn it off. It rocks 0.55° each way every 0.36 s,
  every third tile a little slower so they don't move in step.
- **Dragging a widget in the Customizer** opens a gap at its size where it
  will land. The gap moves once the pointer rests on a new spot for 110 ms
  and has moved on from the last one, so the widgets it pushes never move it
  back. The widgets either side of the gap glow, and every widget that moves
  glides to its place over 340 ms. Calm keeps them still.
- **Durations and easing come from the tokens** in `static/css/input.css`;
  the owner's Motion speed retimes all of them, the paper moves included.
- **A card turn-over is a big moment, and the only one this long.** It takes
  up to 900ms at normal Motion speed (`--ease-out` and `--ease-in-out`;
  the owner's Motion speed scales every card duration through
  `--dur-standard`, and the limits below are at normal speed), is played
  once per card, and only when someone turns a card over, never on something done many times a
  session. Cards that arrive, are dealt or are drawn are placed, not turned.
  "Gone for good" may take up to 1s. "Its moment has come" breathes twice, 1s
  each, and never loops. Moves that only say where a card went (draw, deal,
  shuffle, play, used) stay under 500ms. A turn-over started from the
  keyboard still plays. The deck picks its turn-over from a fixed list; the
  other moves are the same for every deck. Calm fades the card in 200ms and
  nothing travels; Off shows the end at once. A weak device, a screen with
  more than twelve cards in view and the small shape play burn as sweep and
  ink as a fade (a preview stage a Director plays on always shows the real
  turn-over, except on the small shape or a weak device); at most one card turns at a time per viewer and a deal moves at most
  seven cards, 60ms apart (`internal/plugins/decks/static/js/deck_cards.js`).
- **Effects have depth and stay light**: no flat pastel fills, no bounces or
  overshoot outside Site admin's entrance, and nothing that loads a weak
  device. Heavy effects check what the device can do first.
- **Zoom is gentle**: one wheel tick is a small step, never a jump from far to
  close.

### Every interaction

Each interaction maps onto the moves above with these timings. Calm is the
column's version; Off shows the end state.

**Speed follows how often.** A move made many times a session takes 120ms or
less: menus and pickers, a tab switch, another page (`--dur-everyday`,
`--dur-everyday-out`, `--dur-page`, retimed by the owner's Motion speed like the
rest). Anything started from the keyboard is instant. A move that shows where
something came from keeps its full timing: drawers, pull-downs, peeks, pulls,
folds and slide-outs. Nothing a roll plays on every use runs past half a
second; the dice settle in under 480ms.

| Interaction | When | Full | Timing | Calm |
|---|---|---|---|---|
| Hover on a row | pointer over a link row, list row or connection | a soft fill; under Annals also the resting shadow, no movement | 120ms | colour only |
| Hover on a card or button | pointer over a card in a workshop, a button | fill; lifts one depth level | 120ms colour, 200ms lift | colour only |
| Press | any button | sinks 4% with an inner shadow | 60ms down, 200ms up | colour only |
| Heavy press | Site admin, Publish, Delete, Send invites only | sinks 10%, lets go slowly | 70ms down, 280ms up on `--ease-slide` | colour only |
| Keyboard focus | tabbing onto anything | accent ring | 80ms, no movement | same |
| Switch | a setting on or off | knob slides, track fills | 160ms in-out | knob jumps, colour fades |
| Menu or picker | dropdowns, a row's ⋯ menu | Grow out of its button; from the keyboard it appears at once | opens 120ms ease-out (`--dur-everyday`), closes 80ms ease-in | fade |
| Dialog | confirming, a small form on top | backdrop fades; dialog grows from 96% and rises 6px | opens 200ms, closes 150ms | fade |
| Drawer | the phone menu, an edge panel | slides in from its own edge | 280ms ease-out | fade |
| Docked panel | a peek, the AI helper, a docked editor | the page narrows as the panel slides out from behind its edge | 200ms ease-out | fade |
| Hover card | resting on a name or rule word | Peek after 250ms | 120ms | fade |
| Fold | sections, groups, more details | to its real height; arrow turns | 200ms ease-out | opens at once |
| Pull-down | a title's drawer, a small widget's full list | Drape from its edge over the page | 200ms ease-out, 150ms back up | fade |
| Tab switch | changing tab or view | a fade, no rise | 90ms (`--dur-page`) | the same |
| Another page | any link to a new page in the same campaign: the menu, a link in a page's words, a home row, a card | thin accent progress line, then a fade with no rise; the menu stays and the new page opens at its top (`static/js/page_links.js`). A page arrives whole: its tags, connections, words and attributes come with it and it shows once they have drawn. Under Annals a connection Pulls instead | 90ms (`--dur-page`) | line and fade |
| Adding to a list | a new page, a tag | the row Folds open, fades in, Glows | 200ms, glow fades over 1.2s | fade and glow |
| Removing from a list | deleting, unlinking | the row fades and Folds closed | 160ms ease-in | fade, space closes at once |
| Dragging | reordering, moving between groups | lifts to depth 3 with a slight tilt; drops into place | 120ms pick up, 200ms drop | lift shadow only |
| Count changes | a badge or number updating | the new number grows in from 70% | 280ms | number swaps |

## Look

- **Pages are quiet.** Prose, connections, link lists and lists of pages sit
  on the page with no card around them; rows are separated by hairline rules
  (`--color-border-light`) and lift with a soft fill on hover. An edge and a
  filled panel (`--color-bg-secondary`, radius 12, `--elev-resting`) are kept
  only where they carry meaning: fact panels, fields, pictures' frames, a
  selected row (a tint and a 2px accent edge on its leading side), and tools.
  `static/css/page_look_annals.css` is the reference.
- **Workshops are framed** on the same tokens: cards and panels on
  `--color-bg-secondary` with a 1px edge, a rail, an inspector and the save
  bar, as in `customize_shell.css`.
- The corner, depth, glow and face rules below describe the base kit,
  Material. Another style kit may replace them on the pages it dresses, only
  as its own row under **Style kits** says.
- **The sign-in page is three doors over a scene.** *Sign in*, *I'm new* and
  *I have a code* are tabs (`/login`, `/register`, `/join` each open their
  own) on one floating panel with no box around the form. Nothing hangs from
  these tabs, so the open one is underlined in the accent with no side line.
  A painted scene, softly blurred (more the farther back) but clear enough to
  tell what it is, sits behind it and follows the tab (castle, dragon, tavern); its
  four layers drift on `--dur-ambient` and hold still under Calm
  and Off. A site admin's picture or colours replace the scenes, and a saved
  plain look shows the panel on the page colour
  (`internal/templates/layouts/site_doors.templ`, `static/css/auth_doors.css`;
  art rebuilt by `tools/build-signin-scenes.mjs`).
- Theme tokens (`bg-surface`, `text-fg`, `text-fg-muted`, `border-edge`,
  `text-accent`), never hard-coded colours, and both light and dark. Dark mode
  uses the same rules with lighter surfaces and a lighter accent, not glows
  (Lumen's glow is its kit's character and the one exception).
- **A card's materials are fixed colours.** Iron, brass, steel, stone and the
  gold of a rare card, and the ten kind colours a deck paints its kinds and
  backs from, are defined once in `static/css/decks_card.css` (`MATERIALS`
  and `PALETTE`) and read the same in light and dark: a material is an
  object, and it must look the same on either page. Fittings and effects
  (rivets, chains, the ember, the bolt) are materials too, so the stylesheet
  has no raw colour outside those two blocks. Everything else on a card is a token. A material's ink reaches 4.5:1 on its
  own field (`test/js/deck_card_contrast.test.mjs`), and no card has a paper
  or parchment texture.
- **Colour roles**: page `--color-bg-primary`, panel `--color-bg-secondary`,
  hover and alternate rows `--color-bg-tertiary`, menu `--color-sidebar-bg`,
  headings `--color-text-primary`, labels `--color-text-secondary`, hints and
  dates `--color-text-muted`. Both text greys reach 4.5:1 on the page, panel
  and alternate-row fills in light and dark (a custom page tone is nudged to
  match), so nothing a reader needs is faint. `--color-text-faint` is for
  disabled controls and decoration only. A card says when it was last changed
  as "Edited 2 days ago" in the label grey, with the exact time in the
  element's `title` and `datetime`, and never fills a missing description
  with "No description"; a standing instruction sits behind a quiet word
  ("How linking works") and a short placeholder says only what the field is.
  Menu group names use the menu's label grey, not its 3:1 count grey.
- **One accent.** The accent (`--color-accent`, the campaign's colour) marks
  what you can act on and where you are: links (underlined at 40%), the
  selected row's edge, focus, the title's rule, group and section labels, and
  the Glow. It is never a fill behind content or a second decorative colour.
- **State colours mean state.** Green, amber and red (`--color-ok-rgb`,
  `--color-warn-rgb`, `--color-bad-rgb`) only ever mean state. Amber is also
  the **Director's mark**: DM-only content carries the `cb-dm` mark and, on a
  row or block, a 3px amber edge (`data-dm-only`), so no other meaning of
  amber shares a page with it. Site admin is the one place red is the accent,
  to say that changes there reach the whole site.
- **Depth has four levels**: 0 flat (pages, prose, lists, `--elev-static`), 1
  resting (fact panels, workshop cards, buttons, `--elev-resting`), 2 lifted
  (hover in a workshop, menus, hover cards, `--elev-hover`), 3 above
  (dialogs, dragging, `--elev-dragged`). A thing rises one level when hovered
  or picked up and returns when let go; a row on a page rises from 0 to
  resting on hover, with no movement; a pressed button sinks below level 1
  with an inner shadow. Dark mode uses deeper shadows and lighter surfaces,
  not glows.
- **Corners**: 8 for controls and rows, 12 for panels, dialogs, drawers and
  pictures, 4 for tags, 6 for small things, pills for counts and status
  labels. Nothing sharper than 4 or rounder than 12 except pills, the
  Customizer's own frames (tiles 14, the phone preview 28), which stand for
  a device, and the corners a style kit names (Sharp's square frames,
  Flowing's uneven rounded ones, Sketchbook's hand-drawn ones).
- **Corners and edges are tokens** in `static/css/input.css`:
  `--shape-r-tag` (4), `--shape-r-small` (6), `--shape-r-ctl` (8),
  `--shape-r-panel` (12), `--shape-edge` (a box's edge) and `--shape-rule`
  (a rule between rows). Page parts use them, never fixed values, so each
  style kit sets them once in `style_kits.css`. Pills and circles stay fixed.
- **Type**: headings in the campaign's heading face; when the owner picked
  none, pages under Annals use tall capitals (Oswald, 600, set by
  `AppearanceCSS`) and everything else Inter. Page titles 24 to 40 (fluid)
  at a tight line height with the accent rule under them; 20 semibold section
  headings; 16 semibold block headings with a hairline under them; 14
  reading text and controls; 12.5 labels, hints and timestamps; 11 caps
  group labels, tracked, in the accent. Reading text stays near 62 to 70
  characters wide; numbers in columns are tabular.
- **Spacing is on steps of 4** (4, 8, 12, 16, 24, 32, 48): 8 inside a
  control, 12 to 16 between related things, 24 to 32 between sections. Gaps
  belong to layouts, not to each item. Space, not a box, groups things on a
  page.
- **The header is slim**: 48px under the quiet look unless the owner picked
  the tall one; every header function stays.
- **Icons are few, one colour and unboxed.** Monochrome Font Awesome in the
  text colour, or the accent in a tool's selected state.
  Nothing sits behind an icon at rest (no tinted square, circle or border);
  a frame shows only on hover, as the Icon weight under **The material
  rules** says. Colour is never decoration, a category's colour never tints
  its icon, an emoji is never an icon, and an empty page has no placeholder
  icon.
- **An icon stays only where it is the control, or a landmark**: where a
  word won't fit, or where people find a thing by its place. That is the
  header's tools, the three dots that open a menu, pens and close marks, and
  the sidebar, which folds down to icons. A button or a menu row that has a
  word has no icon. A heading is the exception: it may carry an icon in
  front of its words, because it helps people find the block, in the
  heading's own colour and never the accent. Marks that carry meaning stay:
  the Director's amber mark, warnings, the Table's die, the pen beside a
  part you can edit.
- **A row that names a page starts with the name.** In search, a picker or a
  list, nothing sits in front of the name: no category icon, square or dot.
  The kind follows as a quiet word at the row's end, and a page that has a
  picture shows a small one there, its own and never a stand-in; a page with
  none shows none. An owner still picks each category's icon in the
  Customizer, and it shows in the sidebar. An owner may bring category icons
  back beside page names, and choose their colour theme, in the Customizer's
  Icons section; the default is the rule as written.
- Screens not yet brought to these three icon rules: TODO(#2276).
- Buttons and pills size to their content; nothing stretches full width after
  a state change.
- Words on screen are plain and short. No developer terms, IDs, or version
  strings that aren't real. A button says what happens ("Publish") and its
  message confirms it ("Published"); an error says what went wrong and how to
  fix it, without apologising.
  Headings, buttons, labels and menu rows are in sentence case ("Add a map",
  "New page"); only names keep their capitals (Chronicle, Foundry, an app's
  own name, a campaign's category names).
- **Real-world dates follow the reader.** A real date (a game night, created,
  joined) is written the way the reader's device writes dates, as times
  follow their time zone, with the month always a word. A recent change says
  "Edited 2 days ago". In-world dates are the calendar's own. Screens still
  format dates on the server in two orders: TODO(#2254).

## Phones and tablets

The same screens, folded to the width; never a second design.

- **Nothing is squeezed.** Where the page area is too narrow for its
  columns, the blocks fold into one column instead of crushing. Words are
  never cut off, covered by a control or broken to a word a line to make
  room, and nothing scrolls sideways down to 320 wide.
- **Touch gets 44.** On a touch screen the controls people answer with are
  at least 44 tall (Going, Maybe and Can't included); with a mouse they keep
  their size.
- **A touch screen narrower than a tablet on its side starts with the
  sidebar closed.** The menu button slides it over the page, and it closes
  again when a row is picked, as on a phone. A computer window of the same
  width keeps its docked sidebar.
- **A banner takes one row on a phone**: its sentence wraps beside its
  button.
- **A name in a page's written text opens in the same tab**, on every
  screen, and Back returns. Ctrl-click and a middle click open a new tab; a
  long press opens the page's card, which offers a new tab; links to other
  websites open in a new one and keep the phone's own long-press menu.
- **A game night's long name wraps** onto a second line in Home's Coming
  up; it is never cut short.
- **The top bar folds its tools into one Tools tab below 768 wide.** The bar
  keeps the menu, the campaign name, search, the tab and the picture; the tab
  (small capitals, a hairline under it and up one side) carries the count of
  what waits in the tools it hides, and drapes a shelf from the bar with every
  tool the person has, icon over name, and Find. An entry does what the real
  button does. "Choose what stays on the bar" keeps up to two tools on the bar,
  remembered per browser; none by default. Someone with fewer than two tools
  keeps the bar as it is. The "Viewing as player" banner carries a quiet
  "Back to your view" on every width.
- **The owner's Customize brush is a header tool.** On a computer it sits
  among the tools and opens a small menu that Grows from it: first the place's
  own part of Customize when it has one ("How Character pages are laid out",
  with the quiet path under it), then "This campaign's look", "Everything in
  Customize" and a quiet "Hide this brush". Rows are words with a quiet second
  line, no icons. On a phone it is a shelf entry, Customize, and the menu
  hangs across the top of the page like the bell's list. Hiding it is the
  person's own choice, kept per campaign (hiding it in one campaign leaves it
  shown in the others); Campaign settings › Customize › Header brush brings
  it back.
- **"Try a style kit here" shows the real page in another kit, unsaved.**
  The brush offers it on a page a kit dresses while the page look is
  Material. A strip on the inverse surface sits centred at the window's foot
  (above the table's tab on a phone, never over the page's last line): the
  page's name, the kit and "not saved", the six kits as words with the one on
  the page underlined, and quiet "Keep this kit" and "Put it back". A kit
  pressed redraws the page at once; arrows move between kits and Enter
  picks. The try-out follows the owner across pages in that tab until "Put
  it back" or Escape; "Keep this kit" puts the kit into Customize's draft and
  opens Customize › Look on it. The strip Settles in (Calm fades, Off shows
  it). A page loaded in full during a try-out wears the tried kit from its
  first paint.
- **The phone menu scrolls as one list.** In the drawer the brand row stays
  at the top and the foot at the bottom, and everything between, an open
  category's pages included, moves with one swipe; no part of it scrolls on
  its own. A docked sidebar keeps its fixed top part, and an open category
  scrolls as a whole under it.
- **Side panels become bottom sheets on a phone**: the page peek and the
  Table (under **What is on a page** and **Opening and closing**).
- **A sheet that scrolls keeps the pull to itself**: a fixed sheet's scroll
  area sets `overscroll-behavior: contain`, so pulling down at its top never
  reloads the page. A grab line is drawn only where a swipe on it answers.
- **A workshop previews all three**: Phone, Tablet and Computer (under
  **Editing**).

## Layers

Every surface that stacks over the page takes its z-index from one scale,
the `--z-*` tokens at the top of `static/css/input.css`. A surface picks the
band for its kind and never a number of its own. Lowest to highest:

| Token | Value | What sits in it |
|---|---|---|
| `--z-raised` | 10 | in-page lift: sticky heads, a block's own overlays |
| `--z-chrome` | 20 | the top bar at rest |
| `--z-scrim` | 30 | the dim behind the phone sidebar |
| `--z-drawer` | 40 | the phone sidebar drawer |
| `--z-tab` | 49 | the jot tab |
| `--z-popup` | 50 | hand-built pop-ups and the jot panel |
| `--z-sheet` | 60 | docked sheets, such as the Table bar |
| `--z-menu-lift` | 70 | the top bar while one of its menus is open, the peek and AI panels |
| `--z-modal` | 9999 | hand-built modals that cover everything but toasts |
| `--z-toast` | 10000 | toasts |

- A native `<dialog>` opened with `showModal` is in the top layer and sits
  above every band, so a dialog never needs a number.
- The top bar sits low so full-screen page overlays cover it and a page's own
  bars stay above it. It lifts to `--z-menu-lift` only while one of its menus
  is open, and never over the open phone sidebar.
- The jot tab sits under every pop-up with a backdrop, so a pop-up covers it.
  A sheet that sits lower than the tab hides it while it is open.
- A page bar stays below the top bar's lift, so a menu opened from the top
  bar is never hidden behind it.
- Layers move onto the tokens as each screen is brought to the Material look;
  `tools/check-z-index.sh` stops the count of raw values above 10 from growing.

## Customize goes further

The standard above is the base every campaign starts from. A campaign owner's
Customize choices (`AppearanceData`, emitted as `data-cz-*` on the page) can
make it richer, never break it: Calm and Off still win, and the tools keep
their tokens.

- **Customize opens on a wall of pictures** of everything the owner can
  change, each a miniature of that surface in the campaign's own look (its
  colours, faces, menu and header, unsaved draft included) and its real
  names, with the name and what is set now beneath it. Groups: Shared by
  every page (Site frame, Colours and type, Page style, Hover cards,
  Character sheets, Emails), Each kind of page (one per category, with a
  quiet "All categories"), Home pages, and Apps (one per Customize tab a
  plugin registers, so a new tab adds a picture). Hovering or focusing a
  shared picture lights the part it changes in every other picture and dims
  the pictures it does not touch (touch has no hover). Pressing a picture
  grows it into its workshop: in the frame of the press the picture lifts off
  its tile and flies to where the workshop's stage will be (`data-czs-stage`,
  below the bar across the content column), growing to its width, while the
  rest of the wall steps back to 97% and fades, over 0.92 of `--dur-slide` on
  `--ease-out`. It stays there, whole, while the workshop loads, and fades
  into it once the workshop has drawn (no `aria-busy` left in the stage, or
  1.5 s at most); the bar's tabs come in 30ms apart as the workshop arrives.
  "Everything" and the browser's Back step the workshop back at once (60%,
  98.5%, `--dur-micro`), and when the wall arrives the picture flies from the
  stage into its tile over 0.9 of `--dur-large` on `--ease-in-out` while the
  wall steps forward. Calm fades the picture in place instead of flying it;
  Off and reduced motion swap at once. Escape, a second press or Back during
  a move ends it cleanly. Focus lands on the workshop's name going in and on
  the picture you came from coming back, in view.
  Inside a part the bar names where you are: "‹ Everything", the part's name
  (a category's opens the switcher), the part's own tabs (a category's five,
  Look's rooms, the homes), then Find. On a phone the bar takes two rows:
  "‹ Everything", the name and Find as a 44-square search mark on the first,
  the tabs on the second, scrolling sideways with the edge fade, each 44
  tall.

- **Page look** (`data-cz-page`, `static/css/page_look_annals.css`, chosen in
  Customize › Look › Pages, where Annals is named Material): Annals
  is the Material page look described under Look, and the one new pages and
  widgets are designed in. New campaigns start in Annals; Standard draws the
  same blocks with the older card around each, and stays a choice for
  campaigns that use it; neither moves a block. A
  look styles blocks only through the **shared block parts** every block
  marks: `cb-title`, `cb-head` and `cb-count`, `cb-card` (`cb-facts` keeps
  its edge), `cb-section` with `cb-section-h`, `cb-fact` with `cb-fact-l`
  and `cb-fact-v`, `cb-group`, `cb-link`, and `cb-dm` (the visible mark) with
  `data-dm-only` (the row or block players don't get) for what only the
  Director sees. A new block or package widget marks the same parts to
  follow the look. Standard draws them exactly as before (input.css,
  "Shared block parts"). Under Annals, following a connection pulls the new
  page out from under the connections block ("Motion").
- **Style kits** give a campaign a whole character, set out under **Style
  kits** below.
- **Buttons** (`data-cz-btn`): Lift is the base; Press, Glow and Ink restyle
  it; Keystone is soft, raised and rounded (12px), and gives every button the
  heavy press.
- **Icons** (`data-cz-icons`, `data-cz-icon-colour`): Few is the base; Beside
  names draws a category's icon in front of a page's name in header search, the
  link list, page rows and cards; Everywhere also draws the icon on a button
  or menu row that has a word (`.word-ic`, hidden otherwise). Ink is the
  base colour; Accent takes the campaign accent; Category mixes the category's
  saved colour toward the text colour so every category reads alike.
- **Depth** (`data-cz-elev`, shadows from `czElevation`): Standard is the
  base; Flat, Dramatic, and Ambient, whose shadows are tinted with the accent
  under a faint light from the page's top corner.
- **Motion speed** retimes the duration tokens; **menu highlight** and
  **hover card** looks are their own choices.
- **Entrances** (Customize › Look › Pages › How cards open). Material is the
  one kit where the owner picks how a card opens: Grow, the base (200 ms,
  each component's own), or Bloom (260 ms, into focus from a 6px blur),
  Unfold (260 ms, revealed downward from its top edge, contents fading in
  after 60%) or Drop (set down 22px with weight, 480 ms). The setting shows
  only while the kit is Material; every other kit keeps its own opening and
  the Customizer says so in its place, and the pick is kept. They run on the
  same helper as the kit openings (`static/js/kit_open.js`), on cards and
  panels marked `data-kit-open="card"` (the place line's picker and the page
  files' removal ask so far); a menu or picker carries the bare attribute and
  keeps its quick move. Each closes the same way back, quicker. Calm makes
  it a short fade and Off shows the card at once.
- **Moments** are three switches, each off until the owner turns it on
  (Customize › Look › Motion): Page sheen (an accent sweep across the page
  header over 900 ms), List cascade (the cards of a list marked
  `data-cascade` stagger in 60 ms apart with a fade and an 8px rise, the
  eighth on arriving together) and Save spark (seven accent dots radiate
  from what was pressed over 700 ms when a request that is not a read
  succeeds). They reach the page as `data-cz-moments`; Calm and Off turn each
  one off. Only the entities list is marked `data-cascade` so far.
- **View as player** (the owner's eye button in the header) hides everything
  marked `data-dm-only`, and inline secrets (`data-secret`), while it is on
  (`html[data-view-as-player]`), in any look, and shows what is marked
  `data-player-only` (a count without the Director's rows). It is the owner's
  preview, since the server never sends players that content. Rows are
  marked where they are drawn: DM-only blocks, relations, notes for the DMs,
  DM-only posts and tags, page-table columns, and the sub-pages and
  Referenced by rows a player (no personal grants) wouldn't get. In Annals
  the switch shows what changes: Director-only rows fold away before the
  page reloads as a player sees it, the banner folds in, and coming back
  folds them in with the list-add glow
  (`static/js/widgets/player_view.js`). Calm fades, Off swaps. A secret
  never shows as a gap: a view built for players leaves out the link or row
  that would point at it.
- **Look is a workshop with the example in the middle.** The example site is
  the work, as large as the space left of the panel allows. The open part's
  settings live in a ~300px panel on the right, Page layout's own slide-out
  frame (a 58% sheet from the foot on a phone, Done and a grab line close it),
  with the four rooms as quiet words at its top and the room's parts under
  them. Pressing a part of the example opens it: the part gets a ring and the
  rest softens; settings that dress the whole site (Colours, Type, a starting
  look) leave the example sharp. With nothing open, the room's parts wear
  pencil marks beside them, never over a word; each mark is a button
  ("Change the header") that Tab reaches and Enter or Space opens, as a press
  on the part does. Escape anywhere in the workshop puts the panel away,
  unless focus is in a text field; an open picker or menu closes first. The
  tools float at the foot in Page layout's
  dock: Settings, Looks (the eight starting looks in the panel), Light and
  Dark, the page switch and Hold to see saved (the example shows the saved
  look while it is held, with Space or Enter too); on a phone they wrap onto
  centred rows rather than scroll. Every choice that was
  words carries a sample of what it looks like. The panel's contents swap
  with a fade of at most 150 ms; Calm fades only, Off shows the end state.
- The editor's example site (`static/js/widgets/customize_look.js`,
  `static/css/customize.css`) shows each choice and keeps its numbers in step
  with the server's.
- **Look's example for style kits is one of your own pages.** While the
  Pages part is open, the example column shows one of the owner's pages in a
  frame wearing the kit picked, changed at once on each press: a picture,
  scaled like the example site, inert, with a text alternative. Above it a
  label in the example's label style ("Saltgrave Harbour · in Ornate · not
  saved", or "· as saved"); under it quiet "Another page" and "Walk your
  pages in this kit". When the draft holds unsaved colours or fonts, one
  quiet line says the frame cannot show them. The swap with the example site
  is a fade, instant at Off.

## Style kits

A style kit is a campaign's character: its top bar, dividers, boxes, faces,
palette, how things answer the pointer, and how a card opens and closes. The
owner picks one in the Customizer. There are six, and each one works in light
and dark mode, takes the campaign's colour, and behaves differently as well
as looking different. The signed mockup is the contract for each kit's
character: https://claude.ai/artifact/YMuDg5AgHP7V6L6G5rSDnc. A screen may
vary the details as long as it keeps that character. The owner picks the
kit in Customize › Look › Pages; it puts `data-cz-kit` on the page
(`static/css/style_kits.css`), and only pages in the Material page look wear
it. A card takes its kit's opening by carrying `data-kit-open` and showing
itself with the `hidden` attribute; `static/js/kit_open.js` does the rest. It
is on the place line's picker, the page header's more menu and the armory's
item menu; the page layout menu is still on Drape (TODO(#1548)).

| Kit | Top bar | Dividers and rows | Boxes | Pointer | A card opens | Faces |
|---|---|---|---|---|---|---|
| Material (the base) | tinted surface lifted by a soft shadow; the current place is a raised pill | space and an accent label; hairlines in lists | filled, 12px corners, resting shadow, no edge | lifts (shadow) | grows out of what was clicked, its shape stretching into the card's | Inter |
| Sharp (broadsheet) | masthead: condensed capitals over a thick and a thin rule; places split by short rules, current one underlined | a heavy rule over each section head; hairlines between rows; a dateline | square ink frame, no fill or shadow; heading knocked out of the frame | inverts, nothing moves | unrolls straight down from the edge clicked, quick, no fade | Oswald, Source Serif 4 |
| Ornate (bound volume) | deep band, name centred, a double gilt line broken by a small ornament | a centred flourish between sections; dotted leaders across rows | double gilt frame on warm paper, curled corners | fills with the band colour | swings down from what was clicked on a hinge and settles | Cormorant Garamond, EB Garamond |
| Flowing (watercolour) | a wash between two tints, its lower edge a soft wave; the current place has a wavy underline | a drawn wave line; rows are separate soft "pebbles" | no edge, uneven rounded corners, a faint wash and a low shadow | outlines slowly change shape | spreads from what was clicked like ink in water, its edge settling into shape | Fraunces, Nunito |
| Lumen (soft light) | a night band with a fine line of light under it; a slow sheen crosses the name; the current place is a lit dot | a hairline fading at both ends, with an occasional travelling glint | a fine edge with a soft glow that breathes slowly | glow brightens | a ring of light spreads from what was clicked and the card blooms out of it into focus | Marcellus, Jost |
| Sketchbook (pen on paper) | no band: the name is handwritten over a pen stroke; the current place is circled by hand | a scribbled pen line; section names highlighted; dashed row underlines | hand-inked outline that wobbles slightly, on paper (cream in light, a chalkboard in dark) | gives a small wiggle | a taped note drops out of what was clicked and lands slightly askew | Kalam for headings and short labels, Atkinson Hyperlegible for text |

- **What every kit keeps.** What opens comes out of what was clicked and goes
  back into it, with a visible close; Escape and the rules under **Opening
  and closing** hold. The four control weights, the layout, the Director's
  amber and its 3px edge, state colours meaning state, and the accent marking
  what you can act on stay the same in every kit.
- **A kit's opening replaces Grow and Drape** for cards and panels that come
  out of something clicked on a page. The other moves under **Motion** keep
  their timing in every kit. Under Material the owner may pick that opening
  (Entrances, under **Customize goes further**).
- **Calm and Off still win.** Under Calm or the device's reduced-motion
  setting, every kit's opening is a short fade in place, and every ambient or
  pointer movement stops at rest: Lumen's sheen, glint and breathing hold
  still with a steady glow, Flowing's outlines and Sketchbook's wiggle don't
  move. Off shows the end state. Ambient movement also runs only on what is
  on screen, and stops when the tab is hidden.
- **Faces are each kit's suggestion.** A heading face the owner picked wins
  over the kit's. A hand-drawn or display face is for headings and short
  labels only, never reading text. If a face fails to load, its fallback
  stack is a plain face of the same kind, never a script.
- **Kits dress pages, not tools.** The kit reaches the header and every page
  under the page look. Workshops (the Customizer, settings, site admin,
  editors' own panels) stay in Material so the tools stay predictable. Looks
  that are signed as their own (character sheets, the rulebook, the
  calendar, the quest board, map frames, encounters, the hover card) keep
  them in every kit, with two exceptions: the DM Screen wears the kit,
  since the Director keeps it docked beside the pages at the table, and so does
  the hover card on a time line (under **Opening and closing**).
- **Ornate's gilt is brass** (light `#8a8350`, dark `#b8b07f`), well apart
  from the Director's amber, and does not take the campaign's colour.

### The campaign's colour in a kit

- **The campaign's colour replaces each kit's accent** when the owner has
  picked one, and everything the kit derives from its accent follows it:
  Lumen's glow and line, Flowing's wash, Sketchbook's highlighter and tape.
  With no colour picked, each kit keeps the colour it was designed with. The
  picker's own swatches leave out amber, orange and rose, and a colour
  already stored in the amber range keeps working until the owner picks
  another.
- **Lifted for dark mode.** The light-mode accent is the colour darkened
  slightly (mixed 88% with black). The dark-mode accent is the colour mixed
  55% with white, so one choice reads on both.
- **Colours near the Director's amber are refused** (hue 22 to 58 degrees,
  saturation above 45%, lightness above 30%). The colour picker says why in
  words and keeps the previous colour, and the save refuses the same range
  (`colour.NearAmber`, mirrored in `customize_look.js`).

### Exceptions

Some colours will not read in some kits, and some blocks will not draw well
in some kits. Each has a named way out. None of them is a one-off override
in a template.

- **Contrast is checked per kit and per theme, when the page is drawn.**
  Each kit's accent must reach 4.5:1 against that kit's page and paper as
  link text, and 3:1 as an edge or a glow. A colour that falls short is
  stepped toward the kit's ink in lightness only, keeping its hue, until it
  passes, in that kit and that theme only. Light Lumen, the chalkboard and
  Ornate's warm paper each move a different colour, which is why the check
  is per kit. The Customizer's colour field shows the adjusted swatch beside
  the picked one when this happens.
- **A colour that would read as a state colour is moved off it.** Beside
  the green, amber and red of state, a picked colour within 12 degrees of
  red or green has its colour drained until the two are told apart in both
  themes (`colour.OffState`; the picker says so when it does). Amber is
  refused outright, as above.
- **Expensive effects step down when they cost too much.** Sketchbook's
  hand-drawn edge (the outline drawn twice, a little apart) and Lumen's
  breathing glow are only on boxes, which a page has few of. Rows in every
  kit use a plain edge in the kit's line colour and a glow that doesn't
  breathe.
  Printing uses plain edges and no glow.
- **A block that a kit draws badly can ask to be drawn plain.** A block or
  package widget that has been tried in a kit and found to break (a chart,
  an embedded map, a dense table) marks itself `data-kit-plain`, and is drawn
  with the Material parts inside that kit. Every such case is listed here
  with its kit, its reason and an issue to fix it. No block has needed it
  yet, so the marker is built with the first one.

| Block | Kit | Why it is plain | Issue |
|---|---|---|---|
| none yet | | | |

## Every control has every state

A control isn't finished until it has rest, hover, pressed, keyboard focus,
working and off states.

| Control | Hover | Pressed | Focus | Working | Off |
|---|---|---|---|---|---|
| Button | fill, lifts to depth 2 | the press above | accent ring | spinner and "…ing" label, can't be pressed twice | faded |
| Powerful action | darkens | the heavy press | accent ring | spinner and "…ing" label | faded |
| Text field | no change | n/a | accent edge and soft ring | "Saving…" beside it | faded, not editable |
| Menu row | hover fill | fill, slight press | ring inside | n/a | faded, with the reason on hover |
| Switch | knob shadow grows | knob slides | accent ring | knob waits until saved | faded |
| Editable part | accent hairline and its name | opens its editor | the same hairline and name | "Saving…" in place | no mark |

## Waiting and feedback

- **Under 0.3 seconds, show nothing extra**; a flash of a spinner reads as a
  glitch.
- **A button's action** shows a spinner in the button with what it's doing
  ("Saving…"), and it can't be pressed twice.
  A button gets it from `Chronicle.working(button, on)` (`static/js/theme.js`),
  which an htmx request started by the button, or by the form it submits,
  calls on its own: the ring shows after 0.3 s (CSS `.btn[data-working]`), the
  label becomes `data-working-label` when the button has one, and a second
  press is swallowed. Calm holds the ring still.
- **A page or panel loading** shows grey placeholder lines in the shape of the
  content after 0.3 seconds, then the content fades in over them. Under Calm
  the placeholders stay still.
- **Small saves** (typing, toggles, a single pick) confirm in place with a
  green "Saved" tick that fades.
- **A draft saved from the save bar** shows "Saving…" in the bar, then a
  message at the bottom saying who now sees the change, with Undo.
- **Bigger actions** (create, publish, invite) get a message at the bottom for
  three seconds, with Undo when it can be undone.
  `Chronicle.notify(message, type, { undo: fn })` (`static/js/notifications.js`)
  is that message: bottom of the window, three seconds, an Undo button that
  runs `fn` and closes it, and an error that stays until dismissed.
- **Errors stay until dismissed**, sit next to the thing that failed, and say
  how to fix it. Nothing shakes.
- **Deleting asks first** in a dialog naming exactly what goes, unless it can
  be undone.

## Older looks

Two older looks are still on parts of the site. A change that touches a
screen in one brings that screen (not just the changed part) to the Material
look in the same piece of work, or files the issue to do it.

- **The boxed look (v1)**: raw Tailwind palette classes instead of tokens
  (`bg-white`, `bg-gray-*`, `text-gray-*`, `border-gray-*`, `dark:bg-gray-*`),
  a shadow and a rounded box on every section, emoji as icons. Replace with
  the tokens and the edge vocabulary.
- **The carded look (v2)**: the right tokens, but every section in a
  bordered `.card`, lists as grids of cards, and menus and popovers as boxes
  with a heavy shadow. On a page, take the box away and mark the shared
  block parts; in a workshop the frame stays, on the tokens.
- **Signed looks of their own** (the calendar, the quest board's looks, the
  rulebook's book, the map frames, character sheet styles) stay as signed
  until a new mockup is signed; the tools around them (headers, menus,
  dialogs, lists) follow this page.

## Designing a change

- **Hard design questions get real research**, including apps outside
  TTRPGs (design tools, writing and note apps, maps, games, print and
  museum conventions), and come back as several distinct options, at least
  one of them a new idea rather than the familiar version redrawn. The
  recommendation is marked, and each option is playable.
- **A new design starts from the Material look**, not from an older mockup
  or the Standard page look, and its motion says what physical thing each
  move is.
- A visible change gets a mockup first, on the real page as it is on `main`,
  at shipped quality: never placeholders or a lean out-of-context fragment.
- Motion decisions are shown as playable clips, never stills.
- **A mockup is held to the same bar as a screen.** Every option on a card
  has its own mockup (the card format is `.ai/signoff-cards.md`). Its words can be read at the size it is shown; nothing
  in it is squeezed, cut off or dark on dark; and it holds in light and
  dark.
- A signed mockup is the contract until a new one is signed. A change to a
  look, or to what a feature does, is a new card before it is built. Small
  differences found while building go ahead, and are listed for the operator
  once a week, each with a way to reverse it.
