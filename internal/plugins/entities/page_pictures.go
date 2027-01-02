package entities

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// PagePictures says which pictures a page shows a reader. A page can be open
// to someone and still keep a picture for the Director's team, by its layout,
// as a secret in its text or as a restricted field.
type PagePictures struct {
	repo *entityRepository
	svc  pagePictureServer
}

// pagePictureServer is what PagePictures asks. EntityService is one.
type pagePictureServer interface {
	PageServer
	GetEntityTypes(ctx context.Context, campaignID string) ([]EntityType, error)
}

// NewPagePictures builds the reader.
func NewPagePictures(db *sql.DB, svc pagePictureServer) *PagePictures {
	return &PagePictures{repo: &entityRepository{db: db}, svc: svc}
}

// maxPagePictures bounds how many whole pages are held at once.
const maxPagePictures = 200

// ShownPictures takes the media ids each page uses, by page id, and returns
// the ones the page shows this reader. It does not decide who may open the
// page: that is still FilterViewableEntityIDs' answer. A page that is gone or
// in another campaign shows nothing.
func (p *PagePictures) ShownPictures(ctx context.Context, campaignID string, uses map[string][]string, role int, userID string) (map[string]map[string]bool, error) {
	shown := make(map[string]map[string]bool, len(uses))
	if len(uses) == 0 {
		return shown, nil
	}
	if role >= permissions.RoleOwner {
		for page, ids := range uses {
			shown[page] = idSet(ids)
		}
		return shown, nil
	}
	types, err := p.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("reading categories for pictures: %w", err)
	}
	ids := make([]string, 0, len(uses))
	for id := range uses {
		ids = append(ids, id)
	}
	for start := 0; start < len(ids); start += maxPagePictures {
		pages, err := p.pages(ctx, campaignID, ids[start:min(start+maxPagePictures, len(ids))])
		if err != nil {
			return nil, err
		}
		shownOn(ctx, p.svc, campaignID, role, userID, types, pages, uses, shown)
	}
	return shown, nil
}

func (p *PagePictures) pages(ctx context.Context, campaignID string, ids []string) ([]Entity, error) {
	args := make([]any, 0, len(ids)+1)
	args = append(args, campaignID)
	for _, id := range ids {
		args = append(args, id)
	}
	return p.repo.queryEntities(ctx, "reading pages for their pictures", `SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.id IN (`+sqlPlaceholders(len(ids))+`)`+liveOnly, args)
}

// shownOn adds what each of pages shows the reader to shown. It changes pages.
func shownOn(ctx context.Context, svc PageServer, campaignID string, role int, userID string, types []EntityType, pages []Entity, uses map[string][]string, shown map[string]map[string]bool) {
	all := make([]*Entity, len(pages))
	stored := make([]map[string]bool, len(pages))
	for i := range pages {
		all[i] = &pages[i]
		stored[i] = heldBy(all[i], uses[pages[i].ID])
	}
	// A reference that isn't on the page itself is in one of its open posts.
	posts := svc.KeptFromPlayers(ctx, PostsBlock, all...)
	ServePages(ctx, withoutMentions{svc}, campaignID, role, userID, types, all...)
	for i, e := range all {
		got := heldBy(e, uses[e.ID])
		for _, id := range uses[e.ID] {
			if !stored[i][id] && !posts[e.ID] {
				got[id] = true
			}
		}
		shown[e.ID] = got
	}
}

// heldBy returns which of ids a page, as stored or as served, has in the
// places media references are found.
func heldBy(e *Entity, ids []string) map[string]bool {
	held := make(map[string]bool, len(ids))
	fields := fmt.Sprint(e.FieldsData)
	for _, id := range ids {
		for _, s := range []string{deref(e.ImagePath), deref(e.CoverImagePath), deref(e.EntryHTML), deref(e.PlayerNotesHTML), fields} {
			if strings.Contains(s, id) {
				held[id] = true
				break
			}
		}
	}
	return held
}

// withoutMentions serves pages without looking up whom they mention, which no
// picture depends on.
type withoutMentions struct{ LayoutAudience }

func (withoutMentions) HideUnviewableMentions(context.Context, string, int, string, ...*string) (int, error) {
	return 0, nil
}

func idSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
