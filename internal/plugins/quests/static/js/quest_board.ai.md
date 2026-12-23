# quest_board.js, notice_boards.js, quest_board_kit.js

## Purpose

The two cork-board blocks of the quests plugin; rules and routes are in the
plugin's `.ai.md`.

- **Quest board** sits on a quest page: the notice, the map, the reward tag,
  and the DM's Quest Ledger (steps, rewards, foes, links, looks).
- **Notice boards** sits on a place page or a category dashboard: one or more
  boards of notices, pages, maps, notes and string, and the DM's Board Ledger
  (boards, quests, players, looks).

`quest_board_kit.js` (`window.QuestBoardKit`) is what both share: icons, the
overlay layer (toast, reading sheet), inline editing, the ledger shell, board
dragging, the picker, the live socket and the motion helpers. It must load
before the two widgets.

## Mount

The plugin's `Widgets` registration in `internal/app/routes.go` loads the
scripts on sight (ADR-063), with the kit first in each widget's list. The
markup is `internal/plugins/quests/block.templ`, which also links
`static/css/quest_board.css` and the period fonts.

| Attribute | Meaning |
|---|---|
| `data-endpoint` | `/campaigns/:id/quests/:eid`, `/campaigns/:id/notice-boards/:eid` or `/campaigns/:id/category-boards/:tid`; every sub-URL is built from it |
| `data-campaign-id` | Base for picker, map, page and Armory URLs |
| `data-entity-id` | The page; the category mount has none |
| `data-csrf-token` | Sent on every write; the category mount omits it and `Chronicle.apiFetch` uses the page token |
| `data-can-edit` / `data-can-manage` | Draw the DM controls; the routes enforce the real rules |
| `data-member-role` | Notice boards only: which add-menu entries to draw |

## Data it calls

- Quest board: `GET`/`PUT <endpoint>` (partial PUT carrying `version`; a 409
  reloads), `GET /quests/picker`, and for Hand out rewards the `/handout`
  claim, `POST /armory/give` (form `character_id`, `item_id`, `quantity`, with
  `HX-Request` so the Armory answers 204) and `POST /armory/pay`.
- Notice boards: `GET <endpoint>`, the board, item, order, looks and
  player-items routes under it, and the quest `GET`/`PUT` for stamping a notice
  done.

## Rules

- The server decides what a viewer sees. A player's quest view has no foes,
  hidden steps or hidden pieces; a page they cannot open arrives as
  `concealed`, with no name or id. Never filter here for safety.
- With a `dueCalendar` in the DM view, the ledger's due row is a day picked on
  the campaign calendar and sent as `dueDate`; without one it is the free text
  `notice.due`.
- A board's `fill` list that is not one of the `FILLS` choices (set by the AI
  or the API) still shows, by its statuses. A notice the board placed itself
  offers Hide but not Take it down. Stamping one done reloads the board so it
  can leave.
- On a category page the answer also carries `places`, the pages with boards
  the viewer may open. The block then shows tabs: "All quests" (the category's
  own boards; a player gets it only once it has a board) and one per place. A
  place tab reads and writes that place's own endpoint, so its rules are the
  place page's.
- `unseen` tells the DM why players can't see a pin: "page" (the page is hidden
  from players) or "notice" (hidden on its quest page). For "page" the fold-out
  can show the page through `POST /entities/bulk-visibility`. That does not
  change a page shared with chosen players or in a DM-only category, and the
  toast says so.
- Hand out splits money between the ticked characters and runs one step at a
  time. Each step is claimed on the server before it is paid, so a retry never
  pays or gives twice.
- `QuestBoardKit.live` keeps one socket per campaign. A message about what is
  shown, a reconnect or coming back to the tab refetches through the widget's
  own route. A refetch waits while the viewer is typing, dragging, tying
  string, reading a notice or handing out, so nothing in progress is lost.
- Notice boards also refetch, after a short pause, on `page.changed`,
  `entity.updated` or `entity.deleted` for a page they show, or for any page
  when a board fills itself: showing or hiding a page changes who gets which
  notice.
- While the hand-out panel is open, folding the ledger away asks first if
  something was picked.
- Looping animations slow to rest through `MotionRest` and stop under reduced
  motion.
