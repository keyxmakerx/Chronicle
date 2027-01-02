// discover.go builds Discover, the site's front page: the public worlds as
// somebody who is in none of them may see them.

package campaigns

import (
	"context"
	"log/slog"
	"sort"
	"time"
)

// DiscoverPage is one page of the leading world a visitor can open and read.
type DiscoverPage struct {
	ID, Name, Kind string
	// Line is the page's first paragraph, empty when it has none.
	Line string
}

// DiscoverPageReader reads public worlds' pages as a signed-out visitor finds
// them. The entities plugin answers it.
type DiscoverPageReader interface {
	// LastChanged is when a page a visitor can open last changed, by campaign.
	LastChanged(ctx context.Context, campaignIDs []string) (map[string]time.Time, error)
	// Newest is the pages that changed last, up to limit.
	Newest(ctx context.Context, campaignID string, limit int) ([]DiscoverPage, error)
}

const (
	// discoverWorlds is how many worlds the page shows, and discoverRead how
	// many it picks them from: a world whose pages are busy can have settings
	// nobody has touched in a year, which is the order they are read in.
	discoverWorlds = 24
	discoverRead   = 50
	// discoverLeadPages is how many pages the leading world offers.
	discoverLeadPages = 3
)

// DiscoverView is the front page's worlds: the one that leads, and the rest.
type DiscoverView struct {
	Lead  *Campaign
	Pages []DiscoverPage
	More  []Campaign
	// SkyCalendarID is the leading world's calendar when a visitor may see
	// it: its sky is then drawn over the page. Empty for a world with none,
	// and for one with its own cover picture, which keeps the picture.
	SkyCalendarID string
}

// WantsSky reports whether the page has room for the leading world's sky.
func (v DiscoverView) WantsSky() bool {
	return v.Lead != nil && campaignCardOf(v.Lead, nil).Cover == ""
}

// worlds is every world on the page, in order.
func (v DiscoverView) worlds() []Campaign {
	if v.Lead == nil {
		return nil
	}
	return append([]Campaign{*v.Lead}, v.More...)
}

// publicCampaignLister is the part of the campaign service Discover reads.
type publicCampaignLister interface {
	ListPublic(ctx context.Context, limit int) ([]Campaign, error)
}

// BuildDiscover reads the public worlds and picks the one that leads: the one
// whose readable pages changed last. A world with nothing to read comes after
// every world that has something, in the order the campaigns were edited. It
// is the same page for everyone, members included, because it is the site's
// front page. A failed read draws less, never an error.
func BuildDiscover(ctx context.Context, list publicCampaignLister, pages DiscoverPageReader) DiscoverView {
	worlds, err := list.ListPublic(ctx, discoverRead)
	if err != nil {
		slog.Warn("failed to load public campaigns for discover page", slog.Any("error", err))
	}
	if len(worlds) == 0 {
		return DiscoverView{}
	}
	ids := make([]string, len(worlds))
	for i := range worlds {
		ids[i] = worlds[i].ID
	}
	changed, err := pages.LastChanged(ctx, ids)
	if err != nil {
		slog.Warn("failed to read which public world changed last", slog.Any("error", err))
	}
	sort.SliceStable(worlds, func(i, j int) bool {
		return changed[worlds[i].ID].After(changed[worlds[j].ID])
	})
	if len(worlds) > discoverWorlds {
		worlds = worlds[:discoverWorlds]
	}
	v := DiscoverView{Lead: &worlds[0], More: worlds[1:]}
	if v.Pages, err = pages.Newest(ctx, v.Lead.ID, discoverLeadPages); err != nil {
		slog.Warn("failed to read the leading world's pages", slog.String("campaign_id", v.Lead.ID), slog.Any("error", err))
	}
	return v
}

// discoverCard is a world's card as a visitor sees it: no faces, because the
// people in a campaign are its own business.
func discoverCard(c *Campaign) CampaignCardView {
	v := campaignCardOf(c, nil)
	v.Visitor = true
	return v
}
