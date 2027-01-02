package app

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

type stubNightFiles map[string]*media.MediaFile

func (s stubNightFiles) GetByID(_ context.Context, id string) (*media.MediaFile, error) {
	if f := s[id]; f != nil {
		return f, nil
	}
	return nil, apperror.NewNotFound("media file not found")
}

func (stubNightFiles) FindReferences(_ context.Context, _, id string) ([]media.MediaRef, error) {
	return []media.MediaRef{{EntityID: id}}, nil
}

// unusedNightFiles are files no page uses.
type unusedNightFiles struct{ stubNightFiles }

func (unusedNightFiles) FindReferences(context.Context, string, string) ([]media.MediaRef, error) {
	return nil, nil
}

type everyPlayerOpens struct{}

func (everyPlayerOpens) PlainPlayerCanOpen(context.Context, *media.MediaFile) (bool, error) {
	return true, nil
}

func TestNightPictureAudience(t *testing.T) {
	here, there := "c1", "c2"
	a := &nightPictureAudience{players: everyPlayerOpens{}, files: unusedNightFiles{stubNightFiles{
		"ours":    {CampaignID: &here, MimeType: "image/jpeg"},
		"theirs":  {CampaignID: &there, MimeType: "image/jpeg"},
		"sound":   {CampaignID: &here, MimeType: "audio/mpeg"},
		"nowhere": {MimeType: "image/jpeg"},
	}}}
	for id, want := range map[string]bool{"ours": true, "theirs": false, "sound": false, "nowhere": false, "missing": false} {
		if got, err := a.PlayersCanOpen(context.Background(), here, id); err != nil || got != want {
			t.Errorf("PlayersCanOpen(%s) = %v, %v; want %v", id, got, err, want)
		}
	}
}

// nightPagesStub holds one page per picture, by the picture's id. Its category
// keeps the blocks named in kept for the Director's team.
type nightPagesStub struct {
	pages map[string]entities.Entity
	kept  map[string]bool
}

func (s nightPagesStub) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	e := s.pages[id]
	e.ID, e.EntityTypeID = id, 7
	return &e, nil
}

func (nightPagesStub) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{{ID: 7}}, nil
}

func (nightPagesStub) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = id != "hidden"
	}
	return out, nil
}

func (s nightPagesStub) KeptFromPlayers(_ context.Context, block string, pages ...*entities.Entity) map[string]bool {
	out := map[string]bool{}
	for _, e := range pages {
		out[e.ID] = s.kept[block]
	}
	return out
}

func (nightPagesStub) HideUnviewableMentions(context.Context, string, int, string, ...*string) (int, error) {
	return 0, nil
}

// A picture goes on a night only if a page that uses it shows it to players:
// not one the page's layout keeps for the Director, nor one in a secret.
func TestNightPictureAudience_KeptOnItsPage(t *testing.T) {
	camp := "c1"
	str := func(s string) *string { return &s }
	pages := map[string]entities.Entity{
		"portrait": {ImagePath: str("2026/03/portrait.png")},
		"banner":   {CoverImagePath: str("banner")},
		"intext":   {EntryHTML: str(`<p><img src="/media/intext"></p>`)},
		"secret":   {EntryHTML: str(`<p>x <span data-secret="true"><img src="/media/secret"></span></p>`)},
		"innotes":  {PlayerNotesHTML: str(`<img src="/media/innotes">`)},
		"token":    {FieldsData: map[string]any{entities.TokenFieldKey: "token"}},
		"inpost":   {},
		"hidden":   {ImagePath: str("hidden")},
	}
	files := stubNightFiles{}
	for id := range pages {
		files[id] = &media.MediaFile{ID: id, CampaignID: &camp, MimeType: "image/png"}
	}
	// The block whose being the Director's hides each picture.
	blocks := map[string]string{"portrait": "image", "banner": "cover_image", "intext": "entry", "innotes": entities.NotesBlock, "token": "image", "inpost": entities.PostsBlock}
	for id := range pages {
		for _, kept := range []string{"", "image", "cover_image", "entry", entities.NotesBlock, entities.PostsBlock} {
			a := &nightPictureAudience{files: files, players: everyPlayerOpens{}, pages: nightPagesStub{pages: pages, kept: map[string]bool{kept: true}}}
			want := blocks[id] != "" && blocks[id] != kept
			if got, err := a.PlayersCanOpen(context.Background(), camp, id); err != nil || got != want {
				t.Errorf("%s with %q kept = %v, %v; want %v", id, kept, got, err, want)
			}
		}
	}
}

type stubNightPictureStore map[string]string

func (s stubNightPictureStore) Picture(_ context.Context, id, slot string) (string, error) {
	return s[id+slot], nil
}
func (s stubNightPictureStore) SetPicture(context.Context, string, sessions.NightTarget, string) error {
	return errors.New("an import restores pictures, it does not set them")
}
func (s stubNightPictureStore) RestorePicture(_ context.Context, id, slot, mediaID string) error {
	s[id+slot] = mediaID
	return nil
}

// A night's picture survives a backup, and an import never points a night at a
// file it did not restore.
func TestCampaignExportImport_NightPicture(t *testing.T) {
	ctx := context.Background()
	const file = "0b0e7a5e-0000-4000-8000-000000000001"
	src := &sessionExportAdapter{svc: newFakeSessionService(sessions.Session{ID: "s1", Name: "Low tide", Status: sessions.StatusPlanned}),
		pictures: stubNightPictureStore{"s1": file}}
	out, err := src.ExportSessions(ctx, "c1", func(string) string { return "" })
	if err != nil || len(out) != 1 || out[0].PictureID != file {
		t.Fatalf("export = %+v, %v", out, err)
	}
	for _, restored := range []bool{true, false} {
		got := stubNightPictureStore{}
		imp := &sessionImportAdapter{svc: newFakeSessionService(), pictures: got}
		ids, report := campaigns.NewIDMap("c2"), campaigns.NewImportReport()
		if restored {
			ids.MediaIDs["old"] = file
		}
		if err := imp.ImportSessions(ctx, "c2", "u1", out, ids, report); err != nil {
			t.Fatal(err)
		}
		if (len(got) == 1) != restored || report.HasFailures() == restored {
			t.Errorf("restored %v: pictures %v, report %s", restored, got, report.Summary())
		}
	}
}
