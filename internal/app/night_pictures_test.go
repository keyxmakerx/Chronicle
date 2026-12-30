package app

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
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

type everyPlayerOpens struct{}

func (everyPlayerOpens) PlainPlayerCanOpen(context.Context, *media.MediaFile) (bool, error) {
	return true, nil
}

func TestNightPictureAudience(t *testing.T) {
	here, there := "c1", "c2"
	a := &nightPictureAudience{players: everyPlayerOpens{}, files: stubNightFiles{
		"ours":    {CampaignID: &here, MimeType: "image/jpeg"},
		"theirs":  {CampaignID: &there, MimeType: "image/jpeg"},
		"sound":   {CampaignID: &here, MimeType: "audio/mpeg"},
		"nowhere": {MimeType: "image/jpeg"},
	}}
	for id, want := range map[string]bool{"ours": true, "theirs": false, "sound": false, "nowhere": false, "missing": false} {
		if got, err := a.PlayersCanOpen(context.Background(), here, id); err != nil || got != want {
			t.Errorf("PlayersCanOpen(%s) = %v, %v; want %v", id, got, err, want)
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
