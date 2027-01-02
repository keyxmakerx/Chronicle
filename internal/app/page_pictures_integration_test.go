package app

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// A picture on a page open to everyone, in a block the category's layout keeps
// for the Director, is neither listed for nor served to anyone below the
// Director's team; the same picture on a page that shows it is.
func TestPagePictures_KeptByLayout(t *testing.T) {
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_pagepic_"})
	ctx := context.Background()
	exec := func(q string, args ...any) { t.Helper(); mustGalleryExec(t, db, q, args...) }
	camp, owner, scribe, player := galleryTestUUID(t), galleryTestUUID(t), galleryTestUUID(t), galleryTestUUID(t)
	for _, u := range []string{owner, scribe, player} {
		exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, u, u+"@example.test")
	}
	exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'C', ?, ?)`, camp, "c-"+camp[:8], owner)
	exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'scribe'), (?, ?, 'player')`,
		camp, owner, camp, scribe, camp, player)
	category := func(slug, config string) int64 {
		layout := `{"rows":[{"id":"r","columns":[{"id":"c","width":12,"blocks":[{"id":"t","type":"entry"},{"id":"i","type":"image"` + config + `}]}]}]}`
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, layout_json) VALUES (?, ?, ?, ?, ?)`, camp, slug, slug, slug, layout)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	picture := func(slug string, category int64) string {
		id := galleryTestUUID(t)
		exec(`INSERT INTO media_files (id, campaign_id, uploaded_by, filename, original_name, mime_type, file_size, usage_type, thumbnail_paths)
		      VALUES (?, ?, ?, ?, 'p.png', 'image/png', 1, 'entity', '{}')`, id, camp, owner, id+".png")
		exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, image_path, fields_data, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, '{}', ?, NOW(), NOW())`,
			galleryTestUUID(t), camp, category, slug, slug, id, owner)
		return id
	}
	shown := picture("shown", category("open", ""))
	kept := picture("kept", category("closed", `,"config":{"visibility":"dm_only"}`))

	campSvc := campaigns.NewCampaignService(campaigns.NewCampaignRepository(db), trashUserFinder{}, nil, nil, "http://localhost")
	pages := entities.NewEntityService(entities.NewEntityRepository(db), entities.NewEntityTypeRepository(db), nil)
	files := media.NewMediaService(media.NewMediaRepository(db), t.TempDir(), 1<<20)
	h := media.NewHandler(files)
	h.SetMemberChecker(&mediaMemberCheckerAdapter{svc: campSvc})
	h.SetEntityVisibilityFilter(&entityVisibilityFilterAdapter{svc: pages})
	h.SetPagePictures(entities.NewPagePictures(db, pages))

	for user, sees := range map[string]bool{owner: true, scribe: false, player: false} {
		listed := map[string]bool{}
		list, total, err := h.ListViewableMedia(ctx, camp, user, nil, 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range list {
			listed[f.ID] = true
		}
		if !listed[shown] || listed[kept] != sees || total != len(list) {
			t.Errorf("owner %v: listed %d of %d, kept picture %v, want %v", user == owner, len(list), total, listed[kept], sees)
		}
		for id, want := range map[string]bool{shown: true, kept: sees} {
			f, err := files.GetByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := h.MemberCanOpen(ctx, f, user); err != nil || got != want {
				t.Errorf("owner %v: opens the kept one %v = %v, %v; want %v", user == owner, id == kept, got, err, want)
			}
		}
	}
}

// The media server and the merge decision are both given the rule.
func TestRegisterRoutesWiresPagePictures(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []string{"mediaHandler.SetPagePictures(pagePictures)", "mediaService.SetPagePictures(pagePictures)"} {
		if !strings.Contains(string(src), call) {
			t.Errorf("routes.go no longer calls %s", call)
		}
	}
}
