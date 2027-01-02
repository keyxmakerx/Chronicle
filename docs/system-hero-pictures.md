# Pictures for heroes without one

A game system package can ship a picture per class (or per value of any one
field). A hero with no picture of their own, and no tag with one, shows it.
It is never saved on the hero: change the class and the picture follows, add a
picture and it gives way.

## In `manifest.json`

```json
"hero_pictures": {
  "field": "class",
  "none": { "file": "pictures/none.webp", "small": "pictures/none-small.webp" },
  "pictures": {
    "Fury": {
      "file": "pictures/fury.webp",
      "small": "pictures/fury-small.webp",
      "motion": {
        "drift": [[0.84, 0.22, 0.3, 1.2]],
        "glow": [[0.8, 0.22, 0.4, 0.9]],
        "fog": [0.4, 0.05, 0.02, 0.5],
        "spark": [1, 0.32, 0.1],
        "sparks": 1.2
      }
    }
  }
}
```

- `field` is a field key of the character preset. Values match whatever their
  case.
- `file` is the large picture: square, about 560 pixels, no text in it. `small`
  is a closer, brighter still for cards, lists and chat; without it the large
  one is used.
- Both must be `pictures/<name>.webp` with lower-case letters, digits and `-`,
  a real WebP file, and at most 512 KB. At most 40 pictures.
- `none` is for a hero whose field is still empty. A value with no picture keeps
  Chronicle's own figure.

## Movement

`motion` is optional. Chronicle draws it, in the hero creator and on the hero's
own page only, and shows the still picture when motion is calm or off.

- `drift` and `glow` are up to three spots each: across, down, reach and
  strength. Drift makes smoke and fire move; glow makes light flicker.
- `fog` is red, green, blue and strength. `spark` (and `spark2` for the right
  half) is the colour of rising sparks, and `sparks` is how many.
- `rings` and `rain` are true or false.
- Every number is from 0 to 2. Anything else leaves the picture still.

## What a wrong value does

A bad picture is left out and a bad `motion` is ignored; each is a line in the
package's warnings. Neither stops the package loading. Chronicle serves only the
files named here, so nothing else in `pictures/` can be opened. A campaign's own
uploaded system can't ship pictures.
