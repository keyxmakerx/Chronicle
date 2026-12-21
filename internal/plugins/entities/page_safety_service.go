package entities

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// SetPageSafety wires history, the Trash and the save-clash check into the
// entity service. Without it Delete removes pages for good and nothing is
// versioned, which is what the unit tests' fake repositories expect.
func (s *entityService) SetPageSafety(repo PageSafetyRepository) {
	s.safety = repo
}

// recordVersion adds the page's new title and text to its history. Errors
// are logged, not returned: a save must never fail because history did.
//
// before is the state the save replaced. A page with no history yet gets it
// recorded first (as a baseline) so that very save can be undone too. A save
// by the same person within versionCoalesceWindow of their last one updates
// that row instead of adding another.
func (s *entityService) recordVersion(ctx context.Context, before, after *Entity, kind string) {
	if s.safety == nil || after == nil {
		return
	}
	if k, ok := ctx.Value(versionKindKey{}).(string); ok {
		kind = k
	} else if kind == VersionEdit {
		if isSync, _ := ctx.Value(syncKey{}).(bool); isSync || actorFrom(ctx) == "" {
			kind = VersionSync
		} else if src, ok := changesource.From(ctx); ok && src.Kind == changesource.KindAI {
			kind = VersionAI
		}
	}
	if kind == VersionEdit || kind == VersionSync || kind == VersionAI {
		s.notifyTextChanged(ctx, before, after)
	}
	now := time.Now().UTC()
	var actor *string
	if id := actorFrom(ctx); id != "" {
		actor = &id
	}

	latest, err := s.safety.LatestVersion(ctx, after.ID)
	if err != nil {
		slog.Warn("page history: reading latest version", slog.String("entity_id", after.ID), slog.Any("error", err))
		return
	}

	if latest == nil && before != nil && kind != VersionCreated {
		// Dated when it was last saved, but always before this save.
		at := before.UpdatedAt
		if !at.Before(now) {
			at = now.Add(-time.Millisecond)
		}
		base := &EntityVersion{
			ID: generateUUID(), EntityID: after.ID, Kind: VersionBaseline,
			Name: before.Name, Entry: before.Entry, EntryHTML: before.EntryHTML,
			CreatedAt: at, UpdatedAt: at,
		}
		if err := s.safety.InsertVersion(ctx, base); err != nil {
			slog.Warn("page history: recording baseline", slog.String("entity_id", after.ID), slog.Any("error", err))
			return
		}
	}

	// Only plain saves fold together; a created, restore or baseline row
	// always stays as it was.
	if (kind == VersionEdit || kind == VersionSync) && latest != nil && latest.Kind == kind &&
		sameActor(latest.UserID, actor) && now.Sub(latest.UpdatedAt) < versionCoalesceWindow &&
		now.Sub(latest.CreatedAt) < versionMaxSpan {
		latest.Name, latest.Entry, latest.EntryHTML, latest.UpdatedAt = after.Name, after.Entry, after.EntryHTML, now
		if err := s.safety.ReplaceVersionContent(ctx, latest); err != nil {
			slog.Warn("page history: updating version", slog.String("entity_id", after.ID), slog.Any("error", err))
		}
		return
	}

	v := &EntityVersion{
		ID: generateUUID(), EntityID: after.ID, UserID: actor, Kind: kind,
		Name: after.Name, Entry: after.Entry, EntryHTML: after.EntryHTML,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.safety.InsertVersion(ctx, v); err != nil {
		slog.Warn("page history: recording version", slog.String("entity_id", after.ID), slog.Any("error", err))
		return
	}
	if err := s.safety.PruneVersions(ctx, after.ID, MaxVersionsPerPage); err != nil {
		slog.Warn("page history: pruning", slog.String("entity_id", after.ID), slog.Any("error", err))
	}
}

func sameActor(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// EntryRev returns the page text's revision; 0 without page safety.
func (s *entityService) EntryRev(ctx context.Context, entityID string) (int, error) {
	if s.safety == nil {
		return 0, nil
	}
	return s.safety.EntryRev(ctx, entityID)
}

// SaveEntry saves the editor's text. Without baseRev (an older editor, or no
// page safety) it behaves exactly like UpdateEntry. With it, the save only
// lands if nobody else changed the text since that revision; otherwise the
// stored text and its author come back as an EntryConflict and nothing is
// written, so the editor can let the person choose.
func (s *entityService) SaveEntry(ctx context.Context, entityID, entryJSON, entryHTML string, baseRev *int) (int, *EntryConflict, error) {
	if baseRev == nil || s.safety == nil {
		if err := s.UpdateEntry(ctx, entityID, entryJSON, entryHTML); err != nil {
			return 0, nil, err
		}
		rev, err := s.EntryRev(ctx, entityID)
		return rev, nil, err
	}
	if strings.TrimSpace(entryJSON) == "" {
		return 0, nil, apperror.NewBadRequest("entry content is required")
	}
	entryHTML = sanitize.HTML(entryHTML)

	before, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return 0, nil, err
	}
	searchText := buildSearchText(entryHTML, s.searchFieldsOf(ctx, before.EntityTypeID, before.FieldOverrides, before.FieldsData))

	rev, conflict, err := s.safety.SaveEntryAtRev(ctx, entityID, entryJSON, entryHTML, searchText, *baseRev)
	if err != nil {
		return 0, nil, err
	}
	if conflict != nil {
		if latest, err := s.safety.LatestVersion(ctx, entityID); err == nil && latest != nil {
			conflict.ByName = latest.UserName
			conflict.At = latest.UpdatedAt
		}
		return rev, conflict, nil
	}

	after, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return rev, nil, nil
	}
	s.recordVersion(ctx, before, after, VersionEdit)
	s.publishEntity(ctx, "updated", after.CampaignID, entityID, after)
	return rev, nil, nil
}

// --- History and Trash, as the owner and scribes use them ---

// PageSafetyService serves the History panel and the Trash page.
type PageSafetyService interface {
	// History returns a page's versions, newest first, each with how many
	// lines changed since the one before it, and the index of the version
	// picked by selectedID (the newest when empty or unknown). Only that
	// version carries a word diff: it is the only one shown, and diffing
	// every version of a long page on each open is costly.
	// History lists a page's versions. redact, when set, edits each version's
	// text before the diffs are made, so a reader never gets a part of a
	// page they could not see on the page itself.
	History(ctx context.Context, entityID, selectedID string, redact func(*EntityVersion)) ([]VersionView, int, error)
	// RestoreVersion puts a version's title and text back on the page,
	// saved as a new version so the restore can be undone too.
	RestoreVersion(ctx context.Context, entityID, versionID string) error
	// Version returns one saved version of a page; NotFound when the id
	// names no version of it.
	Version(ctx context.Context, entityID, versionID string) (*EntityVersion, error)
	// RestoreText puts a title and text kept elsewhere back on the page, as
	// RestoreVersion does for a saved version: the result is a new "restore"
	// version, so the undo can be undone too. A nil entry clears the text.
	RestoreText(ctx context.Context, entityID, name string, entry, entryHTML *string) error

	ListTrash(ctx context.Context, campaignID string) ([]TrashItem, error)
	// RestoreFromTrash brings a page and its sub-pages back.
	RestoreFromTrash(ctx context.Context, campaignID, entityID string) (*TrashItem, error)
	// TrashedNoteCount is how many Player Notes sit on a Trash item's pages;
	// 0 when notes aren't wired or the count fails, since the number is
	// only a courtesy and must not block a delete.
	TrashedNoteCount(ctx context.Context, campaignID, rootID string) int
	// SetNoteCounter wires the Player Notes count; nil leaves counts off.
	SetNoteCounter(nc NoteCounter)
	RetentionDays(ctx context.Context) int
	// AddTrashKind lets another plugin's things share the Trash; see
	// trash_kinds.go.
	AddTrashKind(k TrashKind)
	// SetLongTermTrash wires the keeper of removed pages past their Trash
	// days; see LongTermTrash.
	SetLongTermTrash(k LongTermTrash)
	// ListOtherTrash lists the registered kinds' trashed items, newest first.
	ListOtherTrash(ctx context.Context, campaignID string) []TrashedThing
	// RestoreOther brings back one item of a registered kind and returns
	// what it was and the link to it.
	RestoreOther(ctx context.Context, campaignID, kind, id string) (TrashedThing, string, error)
	// StartPurger deletes for good, hourly, pages and registered kinds'
	// items that have waited out the retention. It returns when ctx ends.
	StartPurger(ctx context.Context)
}

// VersionView is a version with its changes against the version before it.
type VersionView struct {
	EntityVersion
	Added   int        // lines added
	Removed int        // lines removed
	Diff    []DiffPart // word-level, for the selected version's preview
	First   bool       // the oldest version: nothing to compare with
}

type pageSafetyService struct {
	repo      PageSafetyRepository
	entities  EntityRepository
	svc       *entityService
	retention TrashRetention
	notes     NoteCounter   // nil: the Trash and delete say nothing about notes
	kinds     []TrashKind   // other plugins' things that share the Trash
	keeper    LongTermTrash // nil: every page goes when its Trash days are over
}

// LongTermTrash names the removed pages to keep after their Trash days are
// over: the pages a player removed, which the owner can still bring back
// from "What players changed". Such a page leaves the Trash list but stays
// whole, links and pictures included, until the keeper lets it go.
type LongTermTrash interface {
	// KeptPages returns the Trash item roots to keep. An error keeps every
	// page this round: nothing is removed on a guess.
	KeptPages(ctx context.Context) ([]string, error)
	// PageRestored tells the keeper a page came back out of the Trash by any
	// route, so it stops keeping it: a later delete must wait out its Trash
	// days like any other page. It must not fail the restore.
	PageRestored(ctx context.Context, campaignID, entityID string)
}

// SetLongTermTrash wires the keeper; see LongTermTrash.
func (p *pageSafetyService) SetLongTermTrash(k LongTermTrash) { p.keeper = k }

// NewPageSafetyService builds the History/Trash service. svc must be the
// entity service SetPageSafety was called on, so restores are versioned and
// broadcast like any other save.
func NewPageSafetyService(repo PageSafetyRepository, entities EntityRepository, svc EntityService, retention TrashRetention) PageSafetyService {
	es, _ := svc.(*entityService)
	return &pageSafetyService{repo: repo, entities: entities, svc: es, retention: retention}
}

func (p *pageSafetyService) History(ctx context.Context, entityID, selectedID string, redact func(*EntityVersion)) ([]VersionView, int, error) {
	versions, err := p.repo.ListVersions(ctx, entityID, MaxVersionsPerPage)
	if err != nil {
		return nil, 0, apperror.NewInternal(err)
	}
	selected := 0
	for i := range versions {
		if versions[i].ID == selectedID {
			selected = i
		}
	}
	texts := make([]string, len(versions))
	for i := range versions {
		if redact != nil {
			redact(&versions[i])
		}
		texts[i] = versionText(&versions[i])
	}
	out := make([]VersionView, len(versions))
	for i := range versions {
		out[i].EntityVersion = versions[i]
		older := ""
		if i+1 < len(versions) {
			older = texts[i+1]
			out[i].Added, out[i].Removed = CountLineChanges(older, texts[i])
		} else {
			out[i].First = true
		}
		if i == selected {
			out[i].Diff = DiffWords(older, texts[i])
		}
	}
	return out, selected, nil
}

// versionText is what a version's diff compares: its title then its text,
// one paragraph per line.
func versionText(v *EntityVersion) string {
	body := ""
	if v.EntryHTML != nil {
		body = HTMLToPlainLines(*v.EntryHTML)
	}
	return strings.TrimSpace(v.Name + "\n" + body)
}

func (p *pageSafetyService) RestoreVersion(ctx context.Context, entityID, versionID string) error {
	v, err := p.repo.FindVersion(ctx, entityID, versionID)
	if err != nil {
		return err
	}
	after, err := p.svc.restoreVersion(ctx, entityID, v)
	if err != nil {
		return err
	}
	slog.Info("page version restored", slog.String("entity_id", entityID), slog.String("version_id", versionID), slog.String("name", after.Name))
	return nil
}

func (p *pageSafetyService) Version(ctx context.Context, entityID, versionID string) (*EntityVersion, error) {
	return p.repo.FindVersion(ctx, entityID, versionID)
}

func (p *pageSafetyService) RestoreText(ctx context.Context, entityID, name string, entry, entryHTML *string) error {
	after, err := p.svc.restoreVersion(ctx, entityID, &EntityVersion{EntityID: entityID, Kind: VersionRestore, Name: name, Entry: entry, EntryHTML: entryHTML})
	if err != nil {
		return err
	}
	slog.Info("page text restored", slog.String("entity_id", entityID), slog.String("name", after.Name))
	return nil
}

// restoreVersion writes a version's title and text back to the page. It
// writes the stored HTML rather than going through Update, whose entry
// input is the edit form's and would re-derive entry_html from it.
func (s *entityService) restoreVersion(ctx context.Context, entityID string, v *EntityVersion) (*Entity, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	before := *entity

	if name := strings.TrimSpace(v.Name); name != "" && name != entity.Name {
		slug, err := s.generateSlug(ctx, entity.CampaignID, name)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		entity.Name, entity.Slug = name, slug
	}
	entity.Entry, entity.EntryHTML = nil, nil
	if v.Entry != nil && strings.TrimSpace(*v.Entry) != "" {
		entry := *v.Entry
		html := ""
		if v.EntryHTML != nil {
			html = sanitize.HTML(*v.EntryHTML)
		}
		entity.Entry, entity.EntryHTML = &entry, &html
	}
	entity.UpdatedAt = time.Now().UTC()
	searchFields := s.searchFieldsOf(ctx, entity.EntityTypeID, entity.FieldOverrides, entity.FieldsData)
	entity.searchFields = searchFields
	entity.changedFrom = &before
	if err := s.entities.Update(ctx, entity); err != nil {
		return nil, apperror.NewInternal(err)
	}
	if entity.Entry != nil {
		if err := s.entities.UpdateEntry(ctx, entityID, *entity.Entry, *entity.EntryHTML,
			buildSearchText(*entity.EntryHTML, searchFields)); err != nil {
			return nil, err
		}
	} else if err := s.entities.UpdateFields(ctx, entityID, entity.FieldsData,
		buildSearchText("", searchFields)); err != nil {
		return nil, err
	}
	s.recordVersion(withVersionKind(ctx, VersionRestore), &before, entity, VersionRestore)
	s.publishEntity(ctx, "updated", entity.CampaignID, entityID, entity)
	return entity, nil
}

// versionKindKey lets a caller label the history row a save produces (a
// restore goes through the same Update as an edit).
type versionKindKey struct{}

func withVersionKind(ctx context.Context, kind string) context.Context {
	return context.WithValue(ctx, versionKindKey{}, kind)
}

func (p *pageSafetyService) ListTrash(ctx context.Context, campaignID string) ([]TrashItem, error) {
	all, err := p.repo.ListTrash(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	// A page kept by the Long-term trash is past its Trash days; it is
	// brought back from "What players changed", not listed here.
	items := all
	if p.keeper != nil {
		cutoff := time.Now().UTC().AddDate(0, 0, -p.RetentionDays(ctx))
		items = all[:0]
		for _, it := range all {
			if !it.DeletedAt.Before(cutoff) {
				items = append(items, it)
			}
		}
	}
	if len(items) == 0 {
		return items, nil
	}
	counts := p.noteCounts(ctx, campaignID)
	for i := range items {
		items[i].NoteCount = counts[items[i].ID]
	}
	return items, nil
}

func (p *pageSafetyService) SetNoteCounter(nc NoteCounter) { p.notes = nc }

func (p *pageSafetyService) TrashedNoteCount(ctx context.Context, campaignID, rootID string) int {
	return p.noteCounts(ctx, campaignID, rootID)[rootID]
}

// noteCounts totals Player Notes per Trash item (all items when rootIDs is
// empty). Best-effort: a failure logs and yields no counts, so the Trash and
// delete keep working without the extra line.
func (p *pageSafetyService) noteCounts(ctx context.Context, campaignID string, rootIDs ...string) map[string]int {
	if p.notes == nil {
		return nil
	}
	byRoot, err := p.repo.TrashedPageIDs(ctx, campaignID, rootIDs...)
	if err != nil {
		slog.Warn("trash: listing pages to count notes", slog.Any("error", err))
		return nil
	}
	var all []string
	for _, ids := range byRoot {
		all = append(all, ids...)
	}
	if len(all) == 0 {
		return nil
	}
	perPage, err := p.notes.CountByEntities(ctx, campaignID, all)
	if err != nil {
		slog.Warn("trash: counting player notes", slog.Any("error", err))
		return nil
	}
	totals := make(map[string]int, len(byRoot))
	for root, ids := range byRoot {
		for _, id := range ids {
			totals[root] += perPage[id]
		}
	}
	return totals
}

func (p *pageSafetyService) RestoreFromTrash(ctx context.Context, campaignID, entityID string) (*TrashItem, error) {
	item, err := p.repo.FindTrashItem(ctx, campaignID, entityID)
	if err != nil {
		return nil, err
	}
	if _, err := p.repo.RestoreTrashItem(ctx, campaignID, entityID); err != nil {
		return nil, err
	}
	slog.Info("page restored from trash", slog.String("entity_id", entityID), slog.Int("sub_pages", item.SubPages))
	// The ordinary Trash restores without going through "What players
	// changed", so without this a player's old removal would keep the page
	// out of the purge forever once the owner deletes it again.
	if p.keeper != nil {
		p.keeper.PageRestored(ctx, campaignID, entityID)
	}
	if p.svc != nil {
		if e, err := p.entities.FindByID(ctx, entityID); err == nil {
			p.svc.events.PublishEntityEvent("created", campaignID, entityID, e)
		}
	}
	return item, nil
}

func (p *pageSafetyService) RetentionDays(ctx context.Context) int {
	if p.retention == nil {
		return DefaultTrashRetentionDays
	}
	return NormalizeTrashRetention(p.retention.TrashRetentionDays(ctx))
}

// NormalizeTrashRetention maps any stored value onto an offered choice,
// falling back to the default, so a bad setting never purges early.
func NormalizeTrashRetention(days int) int {
	for _, d := range TrashRetentionChoices {
		if d == days {
			return d
		}
	}
	return DefaultTrashRetentionDays
}

// DaysLeft is how many whole days, rounded up, a Trash item has left.
func DaysLeft(deletedAt time.Time, retentionDays int, now time.Time) int {
	left := deletedAt.Add(time.Duration(retentionDays) * 24 * time.Hour).Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + 24*time.Hour - 1) / (24 * time.Hour))
}

func (p *pageSafetyService) purgeOnce(ctx context.Context) {
	cutoff := time.Now().UTC().AddDate(0, 0, -p.RetentionDays(ctx))
	var keep []string
	if p.keeper != nil {
		var err error
		if keep, err = p.keeper.KeptPages(ctx); err != nil {
			slog.Error("trash purge skipped: reading the Long-term trash", slog.Any("error", err))
			p.purgeKinds(ctx, cutoff)
			return
		}
	}
	if !p.releaseCompanions(ctx, cutoff, keep) {
		p.purgeKinds(ctx, cutoff)
		return
	}
	n, err := p.repo.PurgeTrashedBefore(ctx, cutoff, keep)
	if err != nil {
		slog.Error("trash purge failed", slog.Any("error", err))
	} else if n > 0 {
		slog.Info("trash purged", slog.Int("pages", n), slog.Time("cutoff", cutoff))
	}
	p.purgeKinds(ctx, cutoff)
}

// releaseCompanions clears the owner of the companions of the pages about to be
// purged, since the purge cascades their ties away. It reports false when it
// could not, and the round then deletes nothing: a stale owner is worse than a
// page that waits an hour.
func (p *pageSafetyService) releaseCompanions(ctx context.Context, cutoff time.Time, keep []string) bool {
	if p.svc == nil || p.svc.companions == nil {
		return true
	}
	ids, err := p.repo.PurgeableIDs(ctx, cutoff, keep)
	if err == nil {
		err = p.svc.releaseCompanionsOf(ctx, ids)
	}
	if err != nil {
		slog.Error("trash purge skipped: releasing companions", slog.Any("error", err))
		return false
	}
	return true
}

func (p *pageSafetyService) StartPurger(ctx context.Context) {
	p.purgeOnce(ctx)
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.purgeOnce(ctx)
		}
	}
}
