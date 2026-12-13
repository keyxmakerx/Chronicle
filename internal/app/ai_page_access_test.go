package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type fakeAccessPages struct {
	page   *entities.Entity
	grants []entities.EntityPermission
	listed []entities.Entity
	set    *entities.SetPermissionsInput
	setErr error
}

func (f *fakeAccessPages) GetByNameSlug(_ context.Context, _, slug string) (*entities.Entity, error) {
	if f.page != nil && entities.Slugify(f.page.Name) == slug {
		return f.page, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeAccessPages) GetEntityPermissions(context.Context, string) ([]entities.EntityPermission, error) {
	return f.grants, nil
}
func (f *fakeAccessPages) SetEntityPermissions(_ context.Context, _ string, in entities.SetPermissionsInput) error {
	f.set = &in
	return f.setErr
}
func (f *fakeAccessPages) List(context.Context, string, int, int, string, entities.ListOptions) ([]entities.Entity, int, error) {
	return f.listed, len(f.listed), nil
}

type fakeAccessMembers []campaigns.CampaignMember

func (f fakeAccessMembers) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return f, nil
}

var accessMembers = fakeAccessMembers{
	{UserID: "u-owner", DisplayName: "Dana", Role: campaigns.RoleOwner},
	{UserID: "u-pat", DisplayName: "Pat", Role: campaigns.RolePlayer},
	{UserID: "u-sam", DisplayName: "Sam", Role: campaigns.RolePlayer},
	{UserID: "u-twin1", DisplayName: "Twin", Role: campaigns.RolePlayer},
	{UserID: "u-twin2", DisplayName: "twin", Role: campaigns.RolePlayer},
}

func accessRecord(fields map[string]any) aiplug.Record {
	return aiplug.Record{Kind: "page-access", Action: aiplug.ActionUpdate, Name: "Gate", Fields: fields}
}

func grant(t entities.SubjectType, id string, p entities.Permission) entities.PermissionGrant {
	return entities.PermissionGrant{SubjectType: t, SubjectID: id, Permission: p}
}

func TestAIPageAccessPlanAndApply(t *testing.T) {
	owner := aiplug.Actor{UserID: "u-owner", Role: permissions.RoleOwner}
	scribe := aiplug.Actor{UserID: "u-scribe", Role: permissions.RoleScribe}
	// A co-DM reads at the owner's visibility role, which is the UI's gate.
	coDM := aiplug.Actor{UserID: "u-codm", Role: permissions.RoleOwner}
	public := &entities.Entity{ID: "p1", CampaignID: "c1", Name: "Gate", Visibility: entities.VisibilityDefault}
	private := &entities.Entity{ID: "p1", CampaignID: "c1", Name: "Gate", Visibility: entities.VisibilityDefault, IsPrivate: true}
	custom := &entities.Entity{ID: "p1", CampaignID: "c1", Name: "Gate", Visibility: entities.VisibilityCustom}
	customGrants := []entities.EntityPermission{
		{SubjectType: entities.SubjectUser, SubjectID: "u-pat", Permission: entities.PermView},
		{SubjectType: entities.SubjectRole, SubjectID: "2", Permission: entities.PermEdit},
		{SubjectType: entities.SubjectGroup, SubjectID: "7", Permission: entities.PermView},
	}

	tests := []struct {
		name     string
		actor    aiplug.Actor
		page     *entities.Entity
		grants   []entities.EntityPermission
		fields   map[string]any
		action   string
		summary  string
		errHas   string
		wantSet  *entities.SetPermissionsInput
		wantNoop bool
	}{
		{
			name: "owner shares with two members, scribes edit", actor: owner, page: public,
			fields:  map[string]any{"shown_to": []any{"Pat", "sam"}, "editors": []any{"scribes"}},
			summary: "Shown to Pat, Sam and scribes; scribes can edit",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: []entities.PermissionGrant{
				grant("user", "u-pat", "view"), grant("user", "u-sam", "view"), grant("role", "2", "edit")}},
		},
		{
			name: "co-DM follows the UI gate", actor: coDM, page: public,
			fields:  map[string]any{"shown_to": []any{"Pat"}},
			summary: "Shown to Pat; only the Directors can edit",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: []entities.PermissionGrant{grant("user", "u-pat", "view")}},
		},
		{
			name: "scribe refused", actor: scribe, page: public,
			fields: map[string]any{"shown_to": "hidden"}, errHas: "only the campaign owner or a co-DM",
		},
		{
			name: "unknown member refused and the choices listed", actor: owner, page: public,
			fields: map[string]any{"shown_to": []any{"Zed"}}, errHas: "nobody in this campaign (members who can be chosen: Pat, Sam, Twin, twin)",
		},
		{
			name: "two members answering to one name refused", actor: owner, page: public,
			fields: map[string]any{"editors": []any{"Twin"}}, errHas: "more than one member",
		},
		{
			name: "the owner cannot be named", actor: owner, page: public,
			fields: map[string]any{"shown_to": []any{"Dana"}}, errHas: "already sees and edits",
		},
		{
			name: "players is a role for shown_to only", actor: owner, page: public,
			fields: map[string]any{"editors": []any{"players"}}, errHas: "nobody in this campaign",
		},
		{
			name: "hidden", actor: owner, page: public,
			fields:  map[string]any{"shown_to": "hidden"},
			summary: "Hidden: only the Directors see it",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityDefault, IsPrivate: true},
		},
		{
			name: "hidden with editors refused", actor: owner, page: public,
			fields: map[string]any{"shown_to": "hidden", "editors": []any{"Pat"}}, errHas: "cannot be `hidden` and have editors",
		},
		{
			name: "editors alone on a hidden page refused", actor: owner, page: private,
			fields: map[string]any{"editors": []any{"Pat"}}, errHas: "say who it is shown to",
		},
		{
			name: "editors alone on a public page share it with everyone", actor: owner, page: public,
			fields:  map[string]any{"editors": []any{"Pat"}},
			summary: "Shown to everyone; Pat can edit",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: []entities.PermissionGrant{
				grant("role", "1", "view"), grant("user", "u-pat", "edit")}},
		},
		{
			name: "none returns to standard and drops groups with a warning", actor: owner, page: custom, grants: customGrants,
			fields:  map[string]any{"shown_to": "none", "editors": "none"},
			summary: "Shown to everyone, with standard editing",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityDefault},
		},
		{
			name: "clearing editors keeps the sharing and the group", actor: owner, page: custom, grants: customGrants,
			fields:  map[string]any{"editors": "none"},
			summary: "Shown to Pat and a group; only the Directors can edit",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: []entities.PermissionGrant{
				grant("user", "u-pat", "view"), grant("group", "7", "view")}},
		},
		{
			name: "changing the list keeps the editors", actor: owner, page: custom, grants: customGrants,
			fields:  map[string]any{"shown_to": []any{"Sam"}},
			summary: "Shown to Sam, a group and scribes; scribes can edit",
			wantSet: &entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: []entities.PermissionGrant{
				grant("user", "u-sam", "view"), grant("role", "2", "edit"), grant("group", "7", "view")}},
		},
		{
			name: "clearing editors on a standard page is nothing to do", actor: owner, page: public,
			fields: map[string]any{"editors": "none"}, summary: "No change to Gate", wantNoop: true,
		},
		{
			name: "no keys refused", actor: owner, page: public,
			fields: map[string]any{}, errHas: "say what to change",
		},
		{
			name: "delete refused", actor: owner, page: public, action: aiplug.ActionDelete,
			fields: map[string]any{"shown_to": "hidden"}, errHas: "not deleted",
		},
		{
			name: "unknown page refused", actor: owner, page: nil,
			fields: map[string]any{"shown_to": "hidden"}, errHas: "no page named",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pages := &fakeAccessPages{page: tc.page, grants: tc.grants}
			k := aiPageAccessKind{pages: pages, members: accessMembers}
			r := accessRecord(tc.fields)
			if tc.action != "" {
				r.Action = tc.action
			}
			plan := k.Plan(context.Background(), "c1", tc.actor, r)
			if tc.errHas != "" {
				if !strings.Contains(plan.Error, tc.errHas) {
					t.Fatalf("plan error = %q, want it to contain %q", plan.Error, tc.errHas)
				}
				if err := k.Apply(context.Background(), "c1", tc.actor, r); err == nil {
					t.Fatal("Apply wrote a row the plan refused")
				}
				if pages.set != nil {
					t.Fatalf("a refused row wrote %+v", pages.set)
				}
				return
			}
			if plan.Error != "" {
				t.Fatalf("plan error: %s", plan.Error)
			}
			if plan.Summary != tc.summary {
				t.Errorf("summary = %q, want %q", plan.Summary, tc.summary)
			}
			if err := k.Apply(context.Background(), "c1", tc.actor, r); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if tc.wantNoop {
				if pages.set != nil {
					t.Fatalf("a no-op wrote %+v", pages.set)
				}
				return
			}
			if pages.set == nil {
				t.Fatal("Apply did not call SetEntityPermissions")
			}
			got, want := *pages.set, *tc.wantSet
			if got.Visibility != want.Visibility || got.IsPrivate != want.IsPrivate || len(got.Permissions) != len(want.Permissions) {
				t.Fatalf("wrote %+v, want %+v", got, want)
			}
			for i := range want.Permissions {
				if got.Permissions[i] != want.Permissions[i] {
					t.Errorf("grant %d = %+v, want %+v", i, got.Permissions[i], want.Permissions[i])
				}
			}
		})
	}
}

func TestAIPageAccessPageMadeInThePaste(t *testing.T) {
	k := aiPageAccessKind{pages: &fakeAccessPages{}, members: accessMembers}
	r := accessRecord(map[string]any{"shown_to": []any{"Pat"}})
	r.Made = map[string]bool{"gate": true}
	plan := k.Plan(context.Background(), "c1", aiplug.Actor{UserID: "u-owner", Role: permissions.RoleOwner}, r)
	if plan.Error != "" || plan.Summary != "Shown to Pat; only the Directors can edit" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestAIPageAccessExport(t *testing.T) {
	pages := &fakeAccessPages{
		listed: []entities.Entity{
			{ID: "p1", Name: "Gate", Visibility: entities.VisibilityCustom},
			{ID: "p2", Name: "Plain", Visibility: entities.VisibilityDefault},
		},
		grants: []entities.EntityPermission{
			{SubjectType: entities.SubjectUser, SubjectID: "u-pat", Permission: entities.PermView},
			{SubjectType: entities.SubjectRole, SubjectID: "2", Permission: entities.PermEdit},
		},
	}
	k := aiPageAccessKind{pages: pages, members: accessMembers}
	got, err := k.Export(context.Background(), "c1", aiplug.Actor{UserID: "u-owner", Role: permissions.RoleOwner})
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nkind: page-access\naction: update\nname: \"Gate\"\nshown_to: [\"Pat\"]\neditors: [\"scribes\"]\n---\n\n"
	if got != want {
		t.Errorf("export = %q, want %q", got, want)
	}
	if out, _ := k.Export(context.Background(), "c1", aiplug.Actor{UserID: "u-scribe", Role: permissions.RoleScribe}); out != "" {
		t.Errorf("a scribe's export = %q, want none", out)
	}
}
