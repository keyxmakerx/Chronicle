# Player Character Claiming: Operator Guide

Player Character Claiming links player-owned characters to campaign members.
Players can claim unclaimed characters; Scribes and the owner can assign,
reassign and clear ownership. The Characters page shows who owns what, and
every change is in the audit log. It is optional and enabled per campaign.

## Enable

The campaign owner switches it on:

1. Open the campaign, then **Game & features** (under Campaign settings;
   `/campaigns/<id>/extensions`).
2. Under **Features**, find **Player Character Claiming** and click **Enable**
   (it shows **On** when active).

### The "Player Characters" category

Enabling creates a **Player Characters** category nested under the default
**Characters** category, claimable by default. It is not created if the
campaign already has one or has a game system; then the system's character sheet
and fields live on **Characters** itself, which is the claimable type. See it
in the Customizer under **Customize** > **Categories**.

A campaign with a separate system character category (e.g. **Heroes**) beside
**Characters** shows "Your characters are split between ..." on the addon's
setup page. Answering the question there moves its pages into **Characters**,
which takes over the sheet and fields. The old category is turned off, not
deleted, and claims stay.

A category with no explicit claimable setting counts as claimable when its
preset is a character, its slug is `character` or ends in `-character`. The
switch below overrides that either way. A category only the Director team sees
is never claimable.

Scribes and the owner create characters with **New page** in the Player
Characters category, or in any category marked claimable. With a game system,
**Create hero** on the **Characters** page opens the hero creator; a player may
use it too to make their own hero, one at a time, and owns what they make. The
Director adds the campaign's own entries to its pick lists on the **Own entries**
page (`/campaigns/<id>/characters/entries`).

## Player workflow

1. The player opens an unclaimed character and sees "This character is
   unclaimed." with a **Claim character** button.
2. Clicking it claims the page in place: the banner reads "This character is
   yours", and the page then reloads. Everyone else sees **Claimed by <player>**.
3. The character appears in the **Yours** band of the **Characters** page (and
   in **The Party** band if its category is on the party list), the page shows
   the owner's name to everyone who can see it, and the claim is logged.

A player can claim only a character they can see, and never an NPC: a Scribe or the
owner marks it playable first. Claiming one you already own changes nothing. Claiming one owned by someone else shows an error; only a
Scribe or the owner can reassign.

## GM workflow: the Players box

On the **Characters** page, Scribes and the owner get a **Players** button in
the Party head:

- One row per player, with their character as a chip. The **x** on a chip
  unclaims it (owner cleared, claimable again).
- **Give a character** opens a finder; pick a result. With nothing typed it
  lists only free characters. Reassigning is the same: pick the new player.
- **Free to pick** holds playable characters with no owner. **x** removes one
  from the list; **Add a character** adds one.
- A player with no character sees **Pick your character** above the Party,
  listing the free characters they can see.

## Companions: a pet, a retainer or a mount tied to a hero

A companion keeps its own page and stat block (a Creatures page, for a Draw
Steel Beastheart's companion). A Director ties it to one hero, and it then
follows whoever plays that hero: the same player owns it, so they can use the
play controls on it and, in Foundry, own its actor. It sits under the hero in the
party and on the home's party block instead of showing as a second hero.

To tie one (Scribe and up, with the addon on):

1. Open the companion's page (for example Ash, in Creatures).
2. On the page's title line, click **Give to a hero as a pet…**. On a page that
   already is a pet it reads **Change or untie pet…**.
3. Type the hero's name and click **Tie** on the right row. The page reloads with
   "Tyne's companion · played by Dana" (the player sees "Your companion, with
   Tyne").
4. To untie, open the same word and click **Untie**. The companion then has no
   player.

A hero can have several companions; a companion has one hero and cannot have
companions. A playable hero page, a Director-only page, a page hidden from players
or shown only to chosen people, and a page that already has companions of its own
cannot be tied; the panel says why in place. A tied page
cannot be given a player or marked playable on its own: change the hero's player
and the companion follows, or untie it first. When a player leaves, or a practice
hero replaces their old one, the hero's companions go back to no player with it.

## Claimable categories

Under **Customize** > **Categories**, with the addon on:

- **Enable on an existing category:** open the category, go to its
  **Settings** tab, turn on **Players can claim a page**, then **Save
  changes**.
- **Disable:** turn the same switch off and **Save changes**. The claim button
  disappears and its characters leave the Players box.
- **New claimable category:** **New category**, **Create category**, then turn
  the switch on in its **Settings** tab and **Save changes**.

## Audit

Owner only, at `/campaigns/<id>/activity`:

| Action | Label | Example |
|---|---|---|
| `entity.claimed` | claimed | "Alice claimed Tyne" |
| `entity.owner_changed` | reassigned owner of | "GM Bob reassigned owner of Tyne" |
| `entity.companion_changed` | changed the companion tie of | "GM Bob changed the companion tie of Ash" |

The new owner's ID and display name (or `cleared`) are stored with the entry
but not shown in the feed.

## Disabling

Click **On** beside Player Character Claiming under **Game & features**. Then:

- Claim buttons, the Players button and box, and the category claim toggles are
  hidden, and claim and reassign requests are refused.
- A character that already has an owner still shows "Claimed by ...".
- Ownership records are kept; re-enabling shows everything again.

There is no bulk-clear screen. To clear ownership, click **x** on each chip in
the Players box before disabling, or have the server administrator clear
`entities.owner_user_id` directly.

## Troubleshooting

| Message or symptom | Cause and fix |
|---|---|
| "only character entities can be claimed" | The entity's type is not claimable. Check the category's claim switch. |
| "this character is an NPC; …" | A Scribe or the owner adds it under **Free to pick** in the Players box. |
| "entity is already claimed by another player" | Ask a Scribe or the owner to reassign it from the Players box. |
| "player character claiming is not enabled for this campaign" | The addon is off. |
| No claim button | Check, in order: addon shows **On**; the category's claim switch; the character is not already claimed (the banner shows the owner); the player can see the page. |
| Owner shows as "a player" | The owner's account was deleted or left the campaign; the user ID has no name. Reassign from the Players box. |

Enable the addon at campaign start so players are not surprised by new UI, and
keep PCs in a dedicated category apart from NPCs and Companions.

## See also

- Design: `.ai/decisions.md` (ADR-039). Technical details:
  `internal/plugins/entities/.ai.md` §"Player Character Claiming".
- Routes (under `/campaigns/:id`): `POST /entities/:eid/claim` (Player and up,
  must be able to see the page) and `PUT /entities/:eid/owner` (Scribe and up;
  body `{"owner_user_id": "<user id>" | null}`). They are campaign page routes,
  not part of the public API in `docs/api/openapi.yaml`.
