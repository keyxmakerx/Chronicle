# WASM Plugin Reference

The host functions, hooks, limits and HTTP routes a WASM plugin can use. To
write, build and install your first plugin, start with
[`docs/build/wasm-plugin.md`](../docs/build/wasm-plugin.md).

A plugin runs in a sandbox (Extism on wazero). It has no network, and it sees
only the host functions its declared capabilities unlock.

## Rules
- **A call acts for the member who made it.** A page they cannot see reads as
  missing. Changing a page's fields or tags needs their own right to edit it.
- **A hook has no member.** It runs with the campaign Owner's view, so a plugin
  can see hidden pages while it handles one.
- **The campaign comes from the call.** Host functions never read a campaign id
  from their input, and a page of another campaign reads as missing.
- **The calendar is not available.** `get_calendar`, `list_events` and
  `create_event` always return an error, and no `calendar.event_*` hook is sent.
- **Your plugin's `config` values are not passed to it.** They are shown to the
  admin only.
- A plugin loads when a campaign turns its pack on, and again at each server
  start if any campaign uses it. Keep nothing in memory that you cannot lose; use
  the key-value store.

## Host functions
Every function takes a pointer to JSON and returns a pointer to JSON, except
`chronicle_log`, which returns nothing. The answer is `{"data": <result>}` or
`{"error": "..."}`. "Returns" below is what `data` holds.

| Capability | Function | Input | Returns |
|---|---|---|---|
| `log` | `chronicle_log` | `{"level": "info", "message": "..."}` | Nothing. Goes to the server log, cut at 1024 characters |
| `entity_read` | `get_entity` | `{"entity_id": "..."}` | The page |
| `entity_read` | `search_entities` | `{"query": "...", "limit": 20}` | An array of pages. Limit 1 to 100, else 20 |
| `entity_read` | `list_entity_types` | `{}` | An array of categories |
| `entity_write` | `update_entity_fields` | `{"entity_id": "...", "fields": {"key": "value"}}` | `{"ok": true}` |
| `tag_read` | `list_tags` | `{}` | An array of tags |
| `tag_write` | `set_entity_tags` | `{"entity_id": "...", "tag_ids": [1, 2]}` | `{"ok": true}`. Replaces every tag on the page |
| `tag_write` | `get_entity_tags` | `{"entity_id": "..."}` | An array of tags |
| `relation_write` | `create_relation` | `{"source_entity_id", "target_entity_id", "relation_type", "reverse_relation_type", "metadata", "dm_only"}` | The relation |
| `kv_store` | `kv_get` | `{"key": "..."}` | The stored value, or `null` |
| `kv_store` | `kv_set` | `{"key": "...", "value": <any JSON>}` | `{"ok": true}` |
| `kv_store` | `kv_delete` | `{"key": "..."}` | `{"ok": true}` |
| `message` | `send_message` | `{"target_ext_id": "...", "target_slug": "...", "payload": {}}` | `{"ok": true}` |

- The key-value store is kept per campaign and per extension. Two plugins of one
  extension share it.
- Send a `kv_set` value as JSON, not as a string that holds JSON: `kv_get`
  returns exactly what was stored.
- `send_message` calls the target's `on_message` export with
  `{"sender_ext_id": "...", "payload": {}}`. Delivery is not confirmed: `ok` is
  also the answer when the target's extension is off in the campaign.
- Host imports must match these signatures. A Go import of `chronicle_log` that
  declares a result fails to load.

## Hooks
List event names in the manifest's `hooks` and export `on_hook`. It receives:

```json
{
  "type": "entity.created",
  "campaign_id": "camp-456",
  "payload": { "entity_id": "ent-1", "name": "Gandalf", "entity_type_id": 3 },
  "timestamp": "2026-10-12T01:23:45Z"
}
```

| Hook | Sent when | `payload` |
|---|---|---|
| `entity.created` | A page is created | `entity_id`, `name`, `entity_type_id` |
| `entity.updated` | A page changes | same |
| `entity.deleted` | A page is deleted or moved to the Trash, once for each page below it too | same |
| `tag.added`, `tag.removed` | A tag is put on or taken off a page | `entity_id`, `tag_id`, `tag_name` |
| `campaign.deleted` | A campaign is deleted for good | `{}` |

- Hooks run in the background, after the change. The plugin cannot stop it, and
  its return value is only logged.
- A change a plugin makes through a host function sends no hook, to any plugin.
  Without that, a plugin that edits a page on `entity.updated` would hear itself
  forever.

## Testing
`sdk/go/chronicle` has the input types and a `MockHost` that keeps pages, tags
and values in memory:

```go
mock := chronicle.NewMockHost()
_ = mock.AddEntity("ent-1", map[string]any{"name": "Gandalf"})
mock.AddTag("camp-1", chronicle.Tag{ID: 1, Name: "NPC"})
// Run your logic against mock.GetEntity, mock.ListTags, mock.KVSet and so on,
// then check mock.Logs(), mock.EntityTagIDs("ent-1"), mock.Relations().
```

- Declare your own struct for `on_hook` input, as `extensions/example-wasm-go`
  does. The SDK's `HookEvent` has a `data` key where the server sends `payload`.
- `MockHost.SearchEntities` returns every page and ignores the query.
- The [Extism CLI](https://github.com/extism/cli) runs one export on its own
  (`extism call dist/plugin.wasm roll --input '{"expression":"2d6+3"}'`). It has
  no host functions.

## Limits

| What | Default | Most |
|---|---|---|
| Memory (`memory_limit_mb`) | 16 MB | 256 MB |
| Time per call (`timeout_secs`) | 30 s | 300 s (a hook is stopped after 30 s) |
| `update_entity_fields` fields | | 256 KB |
| Key-value key and value | | 100 characters, 64 KB |
| Relation input, message payload | | 64 KB |

## HTTP routes

| Route | Who |
|---|---|
| `POST /campaigns/:id/extensions/wasm/:extID/:slug/call` | Scribe and above, if the campaign has the pack on |
| `GET /campaigns/:id/extensions/wasm/plugins` | Campaign members |
| `GET /admin/extensions/wasm/plugins`, `GET .../plugins/:extID/:slug` | Site admin |
| `POST /admin/extensions/wasm/plugins/:extID/:slug/reload`, `.../stop` | Site admin |

The call body is `{"function": "roll", "input": {"expression": "2d6+3"}}` and the
answer is `{"output": <what the plugin returned>}`, or `{"error": "..."}` with
status 200 when the plugin itself fails.

## Other languages
Any language with an Extism PDK works, for example AssemblyScript
(`@extism/as-pdk`), C (`extism/c-pdk`), Zig (`extism/zig-pdk`) and Haskell
(`extism/haskell-pdk`). A Rust plugin uses the `extism-pdk` crate, a `cdylib`
library and the `wasm32-unknown-unknown` target. `extensions/example-wasm-rust`
shows that shape, but it does not build and it expects a different `on_hook`
input, so copy the Go example's data shapes.
