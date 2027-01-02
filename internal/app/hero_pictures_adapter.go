package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// heroPicturesAdapter gives the entities plugin the pictures a campaign's game
// system ships for heroes without one (systems.HeroPicturesDef).
type heroPicturesAdapter struct{ manifest campaignManifest }

func (a heroPicturesAdapter) HeroPictures(ctx context.Context, campaignID string) entities.HeroPictureSet {
	m := a.manifest(ctx, campaignID)
	if m == nil || m.HeroPictures == nil {
		return nil
	}
	return heroPictureSet{m: m, campaignID: campaignID}
}

type heroPictureSet struct {
	m          *systems.SystemManifest
	campaignID string
}

func (s heroPictureSet) Field() string { return s.m.HeroPictures.Field }

func (s heroPictureSet) For(value string) *entities.HeroPicture {
	p := s.m.HeroPictureFor(s.campaignID, value)
	if p == nil {
		return nil
	}
	out := &entities.HeroPicture{URL: p.URL, Small: p.Small}
	if p.Motion != nil {
		if b, err := json.Marshal(p.Motion); err == nil {
			out.Motion = b
		}
	}
	return out
}
