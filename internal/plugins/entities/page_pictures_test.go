package entities

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// keepsBlocks keeps the named kinds of block for the Director's team.
type keepsBlocks map[string]bool

func (k keepsBlocks) KeptFromPlayers(_ context.Context, block string, pages ...*Entity) map[string]bool {
	out := map[string]bool{}
	for _, e := range pages {
		out[e.ID] = k[block]
	}
	return out
}

func (keepsBlocks) HideUnviewableMentions(context.Context, string, int, string, ...*string) (int, error) {
	panic("a picture doesn't depend on whom a page mentions")
}

// A page shows a picture to a reader only where its layout, its text and its
// fields do. The player who claimed it keeps its picture.
func TestShownPictures(t *testing.T) {
	owner := "p1"
	str := func(s string) *string { return &s }
	for id, tt := range map[string]struct {
		page  Entity
		block string // the block whose being the Director's hides it
		never bool
	}{
		"portrait": {page: Entity{ImagePath: str("2026/03/portrait.png")}, block: imageBlock},
		"banner":   {page: Entity{CoverImagePath: str("banner")}, block: coverBlock},
		"intext":   {page: Entity{EntryHTML: str(`<a data-mention-id="e2" href="/e">@x</a><img src="/media/intext">`)}, block: entryBlock},
		"innotes":  {page: Entity{PlayerNotesHTML: str(`<img src="/media/innotes">`)}, block: NotesBlock},
		"token":    {page: Entity{FieldsData: map[string]any{TokenFieldKey: "token"}}, block: imageBlock},
		"looks":    {page: Entity{FieldsData: map[string]any{TokenLooksFieldKey: []any{map[string]any{"token_image": "looks"}}}}, block: imageBlock},
		"inpost":   {page: Entity{}, block: PostsBlock},
		"secret":   {page: Entity{EntryHTML: str(`<p>x <span data-secret="true"><img src="/media/secret"></span></p>`)}, never: true},
	} {
		for _, kept := range []string{"", imageBlock, coverBlock, entryBlock, NotesBlock, PostsBlock} {
			for _, role := range []int{permissions.RoleNone, permissions.RolePlayer, permissions.RoleScribe} {
				for _, user := range []string{"", owner} {
					page := tt.page
					page.ID, page.EntityTypeID, page.OwnerUserID = "e1", 7, &owner
					shown := map[string]map[string]bool{}
					shownOn(context.Background(), keepsBlocks{kept: true}, "c1", role, user, []EntityType{{ID: 7}}, []Entity{page}, map[string][]string{"e1": {id, "other"}}, shown)
					want := !tt.never && tt.block != kept
					if user == owner && (tt.block == imageBlock || tt.block == coverBlock) {
						want = true
					}
					if got := shown["e1"][id]; got != want {
						t.Errorf("%s, %q kept, role %d, user %q: shown %v, want %v", id, kept, role, user, got, want)
					}
				}
			}
		}
	}
}
