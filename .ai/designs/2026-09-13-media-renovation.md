# Media renovation: record where each picture is used

The plan for issue #733. This page holds the decisions and the work that is left.
How media works today is in `internal/plugins/media/.ai.md`. The rule the plan serves
is ADR-058: a picture is readable when at least one page that uses it is visible to
the viewer.

## The idea

Today `FindReferences` searches the page tables on each check to learn which pages use a
file. The plan replaces the search with a record: a small table that says "file X is used
by Y, in field Z", written on every save and rebuilt at boot. The check becomes one
indexed read, and covers more than pages.

## Built

| Slice | What is in the code |
|---|---|
| M0 | Avatars upload through the media service (`usage_type` `avatar`) and `users.avatar_path` holds a media id |
| Part of M1 | `FindReferences` and `ReferencingEntities` match both a bare id and an old `.../<id>.<ext>` path |
| Part of M3 | `BackfillContentHashes` runs on `App.ShutdownCtx`, so it stops cleanly |
| Part of M5 | Maps answer for their own pictures (`IsShadowedMapImage` and the map-given check), notes through `note_pictures`, Card decks through ADR-078 |
| Part of M6 | `google/uuid` makes media ids. Audio WebM is told from video by reading its tracks |
| Part of M7 | A token's `image_path` may not be an outside address (`validateTokenImagePath`) |

Nothing else below exists yet: no `media_usages` table, no `ResolveReference`, no index panel.

## Decided

The operator answered the four open questions (#730):

1. **The rule reaches everything a picture can hang on**: maps, map tokens, note
   attachments and bestiary art as well as pages. One kind per PR, maps first.
2. **A profile picture is visible to any signed-in user.**
3. **HEIC and AVIF photos are accepted** and converted to JPEG on upload. AVIF as an output
   format is a separate, later choice: encoding it is slow and needs a background queue.
4. **The index is double-checked for good.** When it says yes, re-read the one row that said
   so and confirm it still names the picture. When it has no entry, work the answer out from
   the columns.

Also settled:

- **No column is renamed.** Old backups hold the old shapes for ever, so code that reads all
  of them must exist anyway, and `image_path` is on the wire the Foundry module reads.
- **A file nothing uses keeps the campaign-membership rule** (ADR-058, decision 3). Failing it
  closed would break uploads that are not attached yet.
- **No govips or libvips.** They need cgo and native libraries in both image stages, for two
  thumbnails per upload. `disintegration/imaging` is unmaintained; keep `x/image/draw`.

## Left to do

One slice, one PR. M1 and M6 stand alone; M2, M3, M4 and M5 go in that order.

### M1: one resolver

`media.ResolveReference(value) (mediaID, ok)` becomes the only place that reads a stored
reference, whatever its shape. Today `layouts.normalizeMediaID` and `mediaIDsInPath` each do
part of it. The result must exist in `media_files`, or `"wolf.png"` would resolve to `wolf`.

Shapes: a bare media id; an old disk path whose base name is the id; a `/media/<id>` link
inside HTML (use goquery, already a dependency, and drop the query string); an id inside JSON.

Add a test that freezes the list of columns that can name a picture, so a new one must be
classified. The columns today:

- `entities`: `image_path`, `cover_image_path`, `entry_html`, `player_notes_html`, and the token
  keys in `fields_data`
- `entity_posts.entry_html`, `entity_era_versions.image_path`, `tags.image_path`
- `campaigns.backdrop_path`, and `topbar_style.image_path` in `campaigns.settings`
- `maps.image_id`, `map_tokens.image_path`, `map_drawings.image_id`
- `note_attachments.file_path`, `note_pictures.media_id`, `page_files.media_id`
- `deck_cards.picture`, `crafting_kind_pictures.picture`, `crafting_material_pictures.picture`
- `ai_brought_pictures.media_id`, `users.avatar_path`
- `bestiary_publications.artwork_media_id`, which nothing sets

### M2: the table and its writers

A core migration, with `ExpectedCoreMigrationVersion` raised. Nothing reads the table yet.

```sql
CREATE TABLE IF NOT EXISTS media_usages (
    media_id      CHAR(36)    NOT NULL,
    campaign_id   CHAR(36)    NULL,
    subject_kind  VARCHAR(32) NOT NULL,
    subject_id    CHAR(36)    NOT NULL,
    field         VARCHAR(48) NOT NULL,
    source        VARCHAR(16) NOT NULL DEFAULT 'write', -- write, backfill or import
    first_seen_at TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at  TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (media_id, subject_kind, subject_id, field),
    INDEX idx_media_usages_subject (subject_kind, subject_id),
    INDEX idx_media_usages_campaign (campaign_id, media_id),
    CONSTRAINT fk_media_usages_media
        FOREIGN KEY (media_id) REFERENCES media_files(id) ON DELETE CASCADE
);
```

- The subject has a kind and an id, with no foreign key, because a core migration may not name a
  plugin's table (migration rule 7). A row can therefore outlive its subject, which is why the
  boot pass prunes and why a "yes" is double-checked.
- Each kind registers a resolver that answers "may this viewer see this subject?". Pages use the
  existing `entityVisibilityFilterAdapter`, never a copy.
- A test lists every kind a writer can emit and fails when one has no resolver. An unknown kind
  refuses.

### M3: the boot pass and its admin page

A reconciler started from `RegisterRoutes`, off the main path, on every boot. It never stops the
boot.

- A checkpoint table, one row per kind: last subject id, state (`pending`, `running`, `complete`,
  `failed`), counts, last error, generation. Finding uses does not change the subject, so there is
  nothing in the data to say where a restart left off.
- Page by id (`WHERE id > ? ORDER BY id LIMIT ?`), never by `OFFSET`. Commit the checkpoint with each
  batch. Pause between batches, because the database shares one small machine with every request.
- Prune a kind only after a complete pass over it, and only rows that pass did not see.
- A bad row is counted and skipped. A failed batch stops that kind until someone presses Retry.
- Admin > Storage shows each kind's progress, errors and last error, with Retry. The admin dashboard
  shows a banner while it runs and keeps one when a kind failed. Every number comes from the
  checkpoint table, so a restart does not reset it.

### M4: the access check reads the table

Look up uses, ask each kind's resolver, verify the row that said yes, and fall back to the columns on
a miss. Keep today's behaviour behind a switch for one release, because some people will lose a
picture they can see now. It needs a release note.

**The fallback is never removed.** Exports and backups do not carry usage rows, so an imported or
restored campaign relies on it until the next boot. Pin it with a test.

### M5: more kinds, one PR each

Maps, tokens, notes, bestiary, then backdrops and top bars. Each brings its resolver, its boot pass and
a test that builds the real path, like `internal/plugins/media/existence_oracle_reachability_test.go`.
A wrong resolver shows a picture to someone who should not have it, and no other test would notice.

### M6: formats

- HEIC and AVIF decoders, re-encoded to JPEG like WebP. `gen2brain/avif` and `gen2brain/heic` run on
  wazero, which is already a dependency, so the build stays free of cgo. Check that they are still
  maintained first.
- `gabriel-vasile/mimetype` in place of the hand-written magic-byte table.
- Animated GIFs keep only their first frame today (#641). `HugoSmits86/nativewebp` can write animated
  WebP; it is lossless only, so do not use it for photos.

### M7: cleanups

- Nothing runs `CleanupOrphans` on a schedule (#713).
- Point Data Hygiene's `Referenced` flag at the usage table once M4 has shipped.

## Costs to expect

- Identical uploads merge only when the uploader can see every page that uses the file. More recorded
  uses mean fewer merges and more disk.
- The first boot pass on a large library is slow. Watch it on the admin page.
