// egress_sanitize.go — defense-in-depth sanitization on /api/v1/*
// response payloads. The entity, note, and calendar-event GET handlers
// re-sanitize HTML fields before serialization. INGRESS sanitization
// (write path in each plugin's service.go) is the primary defense; these
// helpers cover historical rows or tooling-inserted rows that slipped past
// ingress, on Foundry-consumer surfaces.
//
// Scope: ONLY the /api/v1/* group handlers. The backup/restore path
// (export_adapters.go / ExportCampaign / POST import) is deliberately NOT
// re-sanitized: it is carved out as lossless. Touching it would silently
// mutate user content during round-trip; don't.
package syncapi

import (
	"context"
	"log/slog"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// sanitizeEntityHTMLForEgress re-sanitizes the HTML-typed fields on
// an entity response copy. Safe to call on a nil pointer (no-op).
// The pointer's referent IS mutated — callers pass a freshly-scanned
// model whose pointer they own; the source-of-truth DB row is not
// touched because the scan produced a separate struct.
func sanitizeEntityHTMLForEgress(e *entities.Entity) {
	if e == nil {
		return
	}
	e.EntryHTML = sanitize.HTMLPtr(e.EntryHTML)
	e.PlayerNotesHTML = sanitize.HTMLPtr(e.PlayerNotesHTML)
}

// sanitizeEntitiesHTMLForEgress applies sanitizeEntityHTMLForEgress
// to every element of a fresh slice (e.g. ListEntities output).
func sanitizeEntitiesHTMLForEgress(es []entities.Entity) {
	for i := range es {
		sanitizeEntityHTMLForEgress(&es[i])
	}
}

// sanitizeNoteHTMLForEgress re-sanitizes the EntryHTML field on a
// note response copy. Safe on nil.
func sanitizeNoteHTMLForEgress(n *notes.Note) {
	if n == nil {
		return
	}
	n.EntryHTML = sanitize.HTMLPtr(n.EntryHTML)
}

// sanitizeNotesHTMLForEgress applies sanitizeNoteHTMLForEgress to
// every element of a fresh slice (e.g. ListNotes output).
func sanitizeNotesHTMLForEgress(ns []notes.Note) {
	for i := range ns {
		sanitizeNoteHTMLForEgress(&ns[i])
	}
}

// sanitizeCalendarEventHTMLForEgress re-sanitizes DescriptionHTML on a
// calendar event response copy. Safe on nil.
func sanitizeCalendarEventHTMLForEgress(e *calendar.Event) {
	if e == nil {
		return
	}
	e.DescriptionHTML = sanitize.HTMLPtr(e.DescriptionHTML)
}

// sanitizeCalendarEventsHTMLForEgress applies the per-event variant to every
// element of a fresh slice (ListEvents output).
func sanitizeCalendarEventsHTMLForEgress(es []calendar.Event) {
	for i := range es {
		sanitizeCalendarEventHTMLForEgress(&es[i])
	}
}

// --- Inline-secret redaction (DM-secret egress) ---
//
// Inline GM secrets are authored as <span data-secret> in the rendered
// HTML and a "secret"-marked text node in the ProseMirror JSON. They must
// be stripped server-side so players never receive the secret content; the
// web enforces this in entities/handler.go (GetEntry / GetPlayerNotes) for
// everyone but the owner and Co-DMs, and the /api/v1/* read path must mirror
// it or a player-role caller reads raw GM prose off entry_html / entry /
// player_notes.
//
// This is a ROLE-AWARE transform, distinct from the role-agnostic XSS
// sanitize above: the owner and Co-DMs see secrets, so a caller whose
// visibility role (visibilityRoleFor, which promotes a Co-DM to Owner) is
// below RoleOwner gets stripped. A Scribe sees what players see. The
// threshold mirrors the web so the two paths can't drift on who sees
// secrets.

// stripEntitySecretsForEgress removes inline GM secrets from an entity
// response copy when the caller's role is below the secret-visibility
// bar (mirrors entities/handler.go GetEntry: not the owner or a Co-DM).
// Owner and Co-DM responses are left untouched. Safe on a nil pointer.
//
// Both representations are scrubbed: the rendered HTML fields via
// StripSecretsHTML (drops the whole <span data-secret> element) and the
// ProseMirror JSON fields via StripSecretsJSON (drops "secret"-marked
// text nodes). Stripping only one would leak the secret through the
// other, since clients may read either.
//
// The pointer's referent is replaced with a fresh pointer to a stripped
// copy (sanitize.* return new strings), so the source-of-truth model the
// caller scanned from the DB is not mutated in place.
func stripEntitySecretsForEgress(e *entities.Entity, role int) {
	if e == nil || role >= int(campaigns.RoleOwner) {
		return
	}
	e.Entry = stripSecretsJSONPtr(e.Entry)
	e.EntryHTML = stripSecretsHTMLPtr(e.EntryHTML)
	e.PlayerNotes = stripSecretsJSONPtr(e.PlayerNotes)
	e.PlayerNotesHTML = stripSecretsHTMLPtr(e.PlayerNotesHTML)
}

// stripEntitiesSecretsForEgress applies stripEntitySecretsForEgress to
// every element of a fresh slice (e.g. ListEntities / sync-pull output).
func stripEntitiesSecretsForEgress(es []entities.Entity, role int) {
	if role >= int(campaigns.RoleOwner) {
		return
	}
	for i := range es {
		stripEntitySecretsForEgress(&es[i], role)
	}
}

// stripEntityFieldsForEgress removes GM-only and owner-only field VALUES from
// a single entity's FieldsData for a caller who is neither GM-tier nor that
// entity's claimed owner. Unlike the inline secret strip above (which only
// touches the HTML/JSON prose fields), this scrubs the custom-field map,
// where a system marks fields gm_only (e.g. Draw Steel's director gm_notes)
// or owner_only (e.g. Draw Steel's backstory). resolveFields returns the
// entity type's declared field defs; the entity's own added fields carry
// the same markers and are gated with them. No-op for
// owner, Co-DM and Bearer callers (role >= Owner). FilterRestrictedFields never
// mutates the input map (nil-safe).
func stripEntityFieldsForEgress(e *entities.Entity, role int, userID string, kept entities.KeptParts, resolveFields func(typeID int) []entities.FieldDefinition) {
	if e == nil || role >= int(campaigns.RoleOwner) {
		return
	}
	e.FieldsData = entities.FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, resolveFields(e.EntityTypeID), userID), false, e.IsOwnedBy(userID))
}

// stripEntitiesFieldsForEgress applies stripEntityFieldsForEgress across
// a fresh slice (ListEntities). The caller passes a resolveFields backed by
// a single batched type load (map[typeID][]FieldDefinition) so this is not
// an N+1 query.
func stripEntitiesFieldsForEgress(es []entities.Entity, role int, userID string, kept entities.KeptParts, resolveFields func(typeID int) []entities.FieldDefinition) {
	if role >= int(campaigns.RoleOwner) {
		return
	}
	for i := range es {
		stripEntityFieldsForEgress(&es[i], role, userID, kept, resolveFields)
	}
}

// withholdTextForEgress makes each mention of a page the caller can't open
// read "a hidden page" in the entities' text, for the same callers the
// secret strip covers: the stored link text is the hidden page's name. One
// batch check covers every entity; a failed check hides every mention.
func (h *APIHandler) withholdTextForEgress(c *echo.Context, campaignID string, role int, userID string, es ...*entities.Entity) {
	if role >= int(campaigns.RoleOwner) || len(es) == 0 {
		return
	}
	texts := make([]*string, 0, 4*len(es))
	for _, e := range es {
		// Fresh copies, so the scanned model's strings are never rewritten
		// under another reader.
		e.Entry, e.EntryHTML = copyPtr(e.Entry), copyPtr(e.EntryHTML)
		e.PlayerNotes, e.PlayerNotesHTML = copyPtr(e.PlayerNotes), copyPtr(e.PlayerNotesHTML)
		texts = append(texts, e.Entry, e.EntryHTML, e.PlayerNotes, e.PlayerNotesHTML)
	}
	if _, err := sanitize.HideMentionsFor(c.Request().Context(), h.entitySvc, campaignID, role, userID, texts...); err != nil {
		slog.Warn("api: checking which mentioned pages a caller can open failed; all are hidden",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// withholdKeptParts clears, in place, what each page's layout keeps for the
// Director from a caller below that, and returns it for the field strip. The
// owner and Co-DMs get the pages whole, with what is kept named on each.
func (h *APIHandler) withholdKeptParts(ctx context.Context, role int, userID string, es ...*entities.Entity) entities.KeptParts {
	kept := entities.KeptPartsOf(ctx, h.entitySvc, es...)
	if role >= int(campaigns.RoleOwner) {
		for _, e := range es {
			e.KeptFromPlayers = kept.Names(e)
		}
		return entities.KeptParts{}
	}
	kept.Withhold(userID, es...)
	return kept
}

// entityPtrs points at each element of es, so a helper can rewrite them.
func entityPtrs(es []entities.Entity) []*entities.Entity {
	out := make([]*entities.Entity, len(es))
	for i := range es {
		out[i] = &es[i]
	}
	return out
}

func copyPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := *p
	return &s
}

// stripSecretsHTMLPtr is the nullable-pointer companion to
// sanitize.StripSecretsHTML: nil in, nil out; otherwise a fresh pointer
// to the stripped HTML. The original referent is not mutated.
func stripSecretsHTMLPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := sanitize.StripSecretsHTML(*p)
	return &s
}

// stripSecretsJSONPtr is the nullable-pointer companion to
// sanitize.StripSecretsJSON: nil in, nil out; otherwise a fresh pointer
// to the stripped ProseMirror JSON. The original referent is not mutated.
func stripSecretsJSONPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := sanitize.StripSecretsJSON(*p)
	return &s
}
