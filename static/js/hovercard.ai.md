# Hover card (`hovercard.js`, `static/css/paper.css`)

The one card every content hover opens: linked pages (`widgets/entity_tooltip.js`),
rule words (`widgets/rulebook.js`), time lines, and any package widget that previews
content. Callers describe the content; the card owns behaviour and look. **Never style
a hover card of your own.**

## Using it

```js
var unbind = Chronicle.hovercard.bind(root, '.my-term', function (el) {
  return { kind: 'Condition', title: 'Grabbed', text: '…',
           link: { href: '/campaigns/1/rules#grabbed', label: 'Open in the rulebook' } };
  // or a Promise of that, or null for no card
}, { pinOnClick: true });
```

| Option | Effect |
|---|---|
| `pinOnClick` | A click pins the card. For words that are not links |
| `corner` | The fading corner in place of the campaign's look (time lines, `<html data-cz-tlpop="corner">`) |
| `kit` | The page's style kit look while `<html data-cz-kit>` is set (time lines) |
| `glance` | A quick card on a list item a click still opens: opens after 150 ms, from the pointer or keyboard focus only, with no long press |

Content fields: `kind`, `kindIcon`, `title`, `locked`, `pic`, `badge` (a second, round
picture on the corner of `pic`), `facts` (`[[label, value]]`), `text`, `foot`,
`link {href, label}`, `extraHTML`. **Everything is escaped but `extraHTML`**, which must
already be safe. Links are followed only for same-site paths, `#` fragments and http(s).

`open`, `update` and `close` drive it by hand, and `html(content)` gives the markup for
a still preview.

## Behaviour

- Opens after the pointer rests 250 ms and closes 180 ms after it leaves, unless it
  moved onto the card. Focus opens it, and Escape closes it and returns focus.
- One card at a time, kept inside the window and flipped above the trigger near the
  bottom. Scrolling closes an unpinned card and moves a pinned one.
- On touch, a long press on a link to a page inside `.prose` opens the card pinned, with
  rows in place of the foot: Open page, Read it below, Open in new tab, Copy link.
  The phone's own link menu stays shut on that link only.
- A trigger inside an open modal dialog gets the card seated in that dialog, because
  everything outside a modal is inert.
- Motion follows the device setting and the campaign's reduce switch.

## Looks

`<html data-cz-hover>` holds the campaign's choice (`Appearance.HoverCard`): absent is
Paper, else `plain`, `night` or `compact`. Paper stays paper in dark mode. `corner` and
`kit` are set per card by their options, never by that attribute. A style kit reaches
the card through the `--kit-tl-*` tokens on `#chc` (`style_kits.css`).

`paper.css` also defines the paper every paper-styled screen uses: the `--paper-*`
tokens and the classes `.paper`, `.paper-stack` (tucks a turned sheet behind its `.paper`
child, so it must not clip), `.paper-kind` and `.paper-title`.

Tests: `test/js/hovercard.test.mjs`, `test/js/timeline_popup_browser.test.mjs` (the
corner), `test/js/timeline_kits_browser.test.mjs` (the kits).
