<h1 align="center">Chronicle</h1>

<p align="center">
  <b>A self-hosted home for your tabletop RPG world.</b><br>
  Lore, heroes, calendars, maps, shops and game nights, for the GM and the players.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-6366f1"></a>
  <img alt="Go 1.27" src="https://img.shields.io/badge/go-1.27-00ADD8">
  <img alt="Status: pre-alpha" src="https://img.shields.io/badge/status-pre--alpha-f59e0b">
</p>

![A campaign's calendar at dusk, with the world's two moons over the coast the party is on](docs/images/readme/calendar.webp)

Chronicle is a web app you run on your own server. The GM builds the world in it, and players open it in a browser to read what they have found out, build their hero, answer for the next game night and spend their money. Campaigns are private until you share them, there is no paid tier, and the data stays in your own database.

It is pre-alpha, so expect rough edges and keep backups.

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/readme/page.webp" alt="A location's page with its picture, linked pages, text and a secret only the GM sees"><br>
      <b>A page for everything</b><br>
      People, places, factions, items and anything else you name a category for, each with its own fields and links to the pages it touches. Write a secret in the middle of a paragraph and only the GM sees it.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/readme/map.webp" alt="A painted hex map of a coast, with towns, roads, forest, mountains and sea"><br>
      <b>Maps you paint</b><br>
      Paint land hex by hex or upload a picture. Pins open pages or other maps, and fog hides what the party hasn't explored.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/readme/shops.webp" alt="A street of painted shops at sunset, each with its name over the door"><br>
      <b>Shops you walk into</b><br>
      Every town gets a street. Put each shop together from painted pieces, stock it, and players step inside to buy. The street follows the campaign's time of day and weather.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/readme/cut-scene.webp" alt="A full-screen cut scene of tentacles in deep water with the words The bells have stopped"><br>
      <b>Cut scenes</b><br>
      Take over the players' screens for a moment: the light goes, something appears, a few words. You choose who sees it, and a scene can stop to ask them a question or call for a roll.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/readme/hero-builder.webp" alt="The hero builder on its first step, with a card for each ancestry and the Dwarf's rules beside them"><br>
      <b>Heroes built from cards</b><br>
      Players pick each part of a hero from cards with the rules beside them. The GM can add the campaign's own entries, and limit or require choices for each player.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/readme/handbook.webp" alt="The Draw Steel handbook open at its Ancestries chapter"><br>
      <b>The rules as a book</b><br>
      A game system's rules open as a book you page through, with a player screen for lookups mid-fight. Add house-rule chapters, rewrite an entry or leave one out.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/readme/home.webp" alt="A player's campaign home with their hero, today in the world, the next game night and the party"><br>
      <b>A home page for each role</b><br>
      Arrange one home for players and another for guests or the people helping you run the game. "View as player" shows you the campaign exactly as they see it.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/readme/ai-review.webp" alt="The AI panel listing the changes an AI asked for, each with Yes and No"><br>
      <b>Your AI asks, you decide</b><br>
      Connect an AI app such as Claude and it can look things up and ask for changes. Nothing changes until you say yes to it. Without a connection, copy the campaign out as text and paste the answer back.
    </td>
  </tr>
</table>

### A calendar with a sky

Set up your own months, weekdays, moons, seasons and eras, start from a ready-made or generated calendar, or use the real one. Events repeat by rule, weather follows the climate where the party is, and the sky over the month shows the sun and moons at that hour.

![The sky over one day on the coast, from midnight to midnight](docs/images/readme/sky.webp)

### Make it look like your world

Start from one of eight looks, then change the colours, type, buttons, header and sidebar. It all waits in a draft until you save, so players never see a half-finished change.

![Clicking through the looks in the Customizer, with the example site changing to match](docs/images/readme/looks.webp)

### And the rest

Each campaign turns on only what it wants, under Campaign settings.

- **Game nights**: date polls, who is free when, RSVPs, and a log of each night.
- **DM Screen**: a dock on every page with the party, the world's date and weather, the fight, the rules, a dice tray, and the shop and stash requests waiting on you.
- **Fights and quests**: plan a fight and run it from the DM Screen or load it in Foundry. Pin quests to a tavern's notice board for players to find.
- **Items and crafting**: item galleries, shared party stashes, and recipes made at benches.
- **Dice, cards and tables**: 3D dice in a set each player picks, card decks for a hero, the party or an event, rolling tables, counters and clocks.
- **Homebrew Workshop**: put trackers, decks and new ancestries together with when-this-then-that rules.
- **Notes and history**: private or shared notes on any page. Pages keep their history, deleted ones wait in the Trash, and save points take a whole campaign back.
- **Import**: bring in an Obsidian vault, or a Notion or Trilium Markdown export.
- **Foundry VTT**: the [Chronicle Sync module](https://github.com/keyxmakerx/Chronicle-Foundry-Module) keeps journals, characters, maps, shops and the calendar in step both ways.
- **Game systems**: [Draw Steel](https://github.com/keyxmakerx/Chronicle-Draw-Steel) installs from Site admin > Game systems & modules. [D&D 5.5e](https://github.com/keyxmakerx/Chronicle-DnD-5.5e) is at an early stage. Chronicle also works with no system at all.
- **Sign-in**: two-factor codes, your own OpenID Connect provider, and guest codes that let someone join one campaign with just a name.
- **REST API**: a key per campaign for pages, maps, calendar, media and sync. See [`docs/api/openapi.yaml`](docs/api/openapi.yaml).

## Quick start

You need Docker with Compose v2.

```bash
git clone https://github.com/keyxmakerx/chronicle.git
cd chronicle
cp .env.example .env
```

Open `.env` and give `SECRET_KEY`, `DB_PASSWORD` and `MYSQL_ROOT_PASSWORD` each a value of its own from `openssl rand -base64 32`. Then start it:

```bash
docker compose up -d
```

Chronicle is at http://localhost:8080 once it has set up its database. The first person to register becomes the site admin.

Before you let players in from outside, read [`docs/deployment.md`](docs/deployment.md). It covers the settings a public server needs, backups, updates and going back to an older version.

## Development

Chronicle is a Go server (Echo, Templ, HTMX, Alpine.js, Tailwind CSS) with MariaDB and Redis. The page editor is TipTap; maps use Leaflet and timelines D3. Features are plugins under `internal/plugins/`, game systems install as packages, and reusable page parts are widgets under `internal/widgets/`.

- [CONTRIBUTING.md](CONTRIBUTING.md): running from source, tests and pull requests. `make help` lists every command.
- [`.ai/architecture.md`](.ai/architecture.md): how it fits together.
- [`docs/build/`](docs/build/README.md): building a game system, widget, content pack or API app.

Bug reports and ideas are welcome as [issues](https://github.com/keyxmakerx/Chronicle/issues).

We studied [World Anvil](https://www.worldanvil.com/), [Kanka](https://kanka.io/), [LegendKeeper](https://www.legendkeeper.com/) and [Obsidian](https://obsidian.md/) while building it. Chronicle's design and code are its own.

## License

[GNU Affero General Public License v3.0](LICENSE).

<sub>The pictures are of a demo campaign running on Chronicle, with the Draw Steel package installed. Chronicle Draw Steel is an independent product published under the DRAW STEEL Creator License and is not affiliated with MCDM Productions, LLC. DRAW STEEL © 2026 MCDM Productions, LLC.</sub>
