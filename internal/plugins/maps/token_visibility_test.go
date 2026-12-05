package maps

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// layerRepo serves layers, shadows and tokens for the visibility rules.
type layerRepo struct {
	idorRepo
	layers  []Layer
	shadows []Drawing
	tokens  []Token
}

func (r *layerRepo) ListLayers(context.Context, string) ([]Layer, error)    { return r.layers, nil }
func (r *layerRepo) ListShadows(context.Context, string) ([]Drawing, error) { return r.shadows, nil }
func (r *layerRepo) ListTokens(context.Context, string, int) ([]Token, error) {
	return append([]Token(nil), r.tokens...), nil
}

func sp(s string) *string { return &s }

func tokenIDs(ts []Token) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func TestListTokens_SharedVisibilityRules(t *testing.T) {
	repo := &layerRepo{
		layers:  []Layer{{ID: "gm1", MapID: "map-1", LayerType: "gm"}, {ID: "tok", MapID: "map-1", LayerType: "token"}},
		shadows: []Drawing{testShadow},
		tokens: []Token{
			{ID: "plain", MapID: "map-1", X: 80, Y: 80},
			{ID: "gm", MapID: "map-1", X: 80, Y: 80, LayerID: sp("gm1")},
			{ID: "other-layer", MapID: "map-1", X: 80, Y: 80, LayerID: sp("tok")},
			{ID: "shadowed", MapID: "map-1", X: 20, Y: 20},
			{ID: "linked-hidden", MapID: "map-1", X: 80, Y: 80, EntityID: sp("ent-hidden")},
			{ID: "linked-seen", MapID: "map-1", X: 80, Y: 80, EntityID: sp("ent-seen")},
		},
	}
	tests := []struct {
		name        string
		role        int
		want        []string
		hiddenLinks bool // linked-hidden keeps its entity id
	}{
		{"player", permissions.RolePlayer, []string{"plain", "other-layer", "linked-hidden", "linked-seen"}, false},
		{"scribe", permissions.RoleScribe, []string{"plain", "other-layer", "linked-hidden", "linked-seen"}, false},
		{"public visitor", permissions.RoleNone, []string{"plain", "other-layer", "linked-hidden", "linked-seen"}, false},
		{"owner", permissions.RoleOwner, []string{"plain", "gm", "other-layer", "shadowed", "linked-hidden", "linked-seen"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewDrawingService(repo).(*drawingService)
			svc.SetEntityVisibilityGate(&fakeEntityVisibilityGate{viewable: map[string]bool{"ent-seen": true}})
			got, err := svc.ListTokens(context.Background(), "map-1", tt.role, "u1")
			if err != nil {
				t.Fatal(err)
			}
			ids := tokenIDs(got)
			if len(ids) != len(tt.want) {
				t.Fatalf("tokens = %v, want %v", ids, tt.want)
			}
			for i := range ids {
				if ids[i] != tt.want[i] {
					t.Fatalf("tokens = %v, want %v", ids, tt.want)
				}
			}
			for _, tok := range got {
				switch tok.ID {
				case "linked-hidden":
					if (tok.EntityID != nil) != tt.hiddenLinks {
						t.Errorf("hidden page link present = %v, want %v", tok.EntityID != nil, tt.hiddenLinks)
					}
				case "linked-seen":
					if tok.EntityID == nil {
						t.Error("a page the viewer can see lost its link")
					}
				}
			}
		})
	}
}

func TestListTokens_NoGateBlanksLinks(t *testing.T) {
	repo := &layerRepo{tokens: []Token{{ID: "a", MapID: "map-1", X: 80, Y: 80, EntityID: sp("e")}}}
	got, err := NewDrawingService(repo).ListTokens(context.Background(), "map-1", permissions.RolePlayer, "u1")
	if err != nil || len(got) != 1 || got[0].EntityID != nil {
		t.Fatalf("got %+v, %v; want the link cleared when no gate is wired", got, err)
	}
}

func TestIsTokenHidden_GMLayerAndShadow(t *testing.T) {
	repo := &layerRepo{
		layers:  []Layer{{ID: "gm1", MapID: "map-1", LayerType: "gm"}},
		shadows: []Drawing{testShadow},
	}
	svc := NewDrawingService(repo)
	tests := []struct {
		name string
		tok  Token
		role int
		want bool
	}{
		{"player, gm layer", Token{MapID: "map-1", X: 80, Y: 80, LayerID: sp("gm1")}, permissions.RolePlayer, true},
		{"owner, gm layer", Token{MapID: "map-1", X: 80, Y: 80, LayerID: sp("gm1")}, permissions.RoleOwner, false},
		{"player, under shadow", Token{MapID: "map-1", X: 20, Y: 20}, permissions.RolePlayer, true},
		{"owner, under shadow", Token{MapID: "map-1", X: 20, Y: 20}, permissions.RoleOwner, false},
		{"player, plain", Token{MapID: "map-1", X: 80, Y: 80}, permissions.RolePlayer, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok := tt.tok
			got, err := svc.IsTokenHidden(context.Background(), &tok, tt.role)
			if err != nil || got != tt.want {
				t.Errorf("got %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestIsOnGMLayer(t *testing.T) {
	repo := &layerRepo{layers: []Layer{{ID: "gm1", LayerType: "gm"}, {ID: "L", LayerType: "drawing"}}}
	svc := NewDrawingService(repo)
	for _, tt := range []struct {
		name  string
		layer *string
		want  bool
	}{
		{"gm layer", sp("gm1"), true},
		{"ordinary layer", sp("L"), false},
		{"no layer", nil, false},
		{"unknown layer", sp("zzz"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.IsOnGMLayer(context.Background(), "map-1", tt.layer)
			if err != nil || got != tt.want {
				t.Errorf("got %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestListDrawings_DropsGMLayerForPlayers(t *testing.T) {
	repo := &shadowRepo{drawings: []Drawing{
		{ID: "on-gm", DrawingType: "freehand", LayerID: sp("gm1")},
		{ID: "free", DrawingType: "freehand"},
	}}
	// shadowRepo has no layers; wrap it so the GM layer exists.
	svc := NewDrawingService(&gmLayerShadowRepo{shadowRepo: repo, layers: []Layer{{ID: "gm1", LayerType: "gm"}}})
	got, err := svc.ListDrawings(context.Background(), "map-1", permissions.RolePlayer, "u1")
	if err != nil || len(got) != 1 || got[0].ID != "free" {
		t.Fatalf("got %+v, %v; want only the unlayered drawing", got, err)
	}
}

type gmLayerShadowRepo struct {
	*shadowRepo
	layers []Layer
}

func (r *gmLayerShadowRepo) ListLayers(context.Context, string) ([]Layer, error) {
	return r.layers, nil
}

// getRepo serves one drawing, layer and token for the by-id handler reads.
type getRepo struct {
	layerRepo
	d Drawing
	l Layer
	t Token
}

func (r *getRepo) GetDrawing(context.Context, string) (*Drawing, error) { c := r.d; return &c, nil }
func (r *getRepo) GetLayer(context.Context, string) (*Layer, error)     { c := r.l; return &c, nil }
func (r *getRepo) GetToken(context.Context, string) (*Token, error)     { c := r.t; return &c, nil }

// The by-id reads of a Director layer, its drawings and its tokens answer as a
// missing id does for anyone below the Director.
func TestDrawingHandler_ByIDReads_GMLayerIs404ForPlayers(t *testing.T) {
	repo := &getRepo{
		layerRepo: layerRepo{layers: []Layer{{ID: "gm1", MapID: "map-1", LayerType: "gm"}}},
		d:         Drawing{ID: "d-1", MapID: "map-1", DrawingType: "freehand", LayerID: sp("gm1")},
		l:         Layer{ID: "gm1", MapID: "map-1", LayerType: "gm", Name: "Secret"},
		t:         Token{ID: "t-1", MapID: "map-1", X: 80, Y: 80, LayerID: sp("gm1")},
	}
	h := NewDrawingHandler(guardMapSvc{}, NewDrawingService(repo))
	reads := map[string]func(*echo.Context) error{
		"drawing": h.GetDrawing,
		"layer":   h.GetLayer,
		"token":   h.GetToken,
	}
	for name, read := range reads {
		for _, tc := range []struct {
			role      campaigns.Role
			dmGranted bool
			want      int
		}{
			{campaigns.RolePlayer, false, http.StatusNotFound},
			{campaigns.RoleScribe, false, http.StatusNotFound},
			{campaigns.RoleScribe, true, http.StatusOK},
			{campaigns.RoleOwner, false, http.StatusOK},
		} {
			e := echo.New()
			c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "mid", Value: "map-1"},
				{Name: "did", Value: "d-1"}, {Name: "lid", Value: "gm1"}, {Name: "tid", Value: "t-1"}})
			c.Set("campaign_context", dmWriteCampaignCtx(tc.role, tc.dmGranted))
			got := http.StatusOK
			if err := read(c); err != nil {
				var ae *apperror.AppError
				if !errors.As(err, &ae) {
					t.Fatalf("%s role %d: unexpected error %v", name, tc.role, err)
				}
				got = ae.Code
			}
			if got != tc.want {
				t.Errorf("%s, role %d, granted %v: status %d, want %d", name, tc.role, tc.dmGranted, got, tc.want)
			}
		}
	}
}

func TestCreateDrawing_TextColourMustBeAColour(t *testing.T) {
	for _, tt := range []struct {
		name     string
		colour   string
		imported bool
		wantErr  bool
		want     string
	}{
		{"hex", "#ff0000", false, false, "#ff0000"},
		{"hex with alpha", "#ff000080", false, false, "#ff000080"},
		{"empty falls back to the default", "", false, false, "#000000"},
		{"style injection", "red;background:url(//x/y)", false, true, ""},
		{"attribute breakout", `#fff" onmouseover="x`, false, true, ""},
		{"named colour", "red", false, true, ""},
		{"imported junk becomes the default", "red;x:y", true, false, "#000000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &gateRepo{}
			d, err := NewDrawingService(repo).CreateDrawing(context.Background(), CreateDrawingInput{
				MapID: "map-1", DrawingType: "text", Points: pts(`[{"x":1,"y":1}]`),
				TextContent: sp("hi"), StrokeColor: tt.colour, Imported: tt.imported, CallerRole: permissions.RoleOwner,
			})
			if tt.wantErr {
				if err == nil || repo.created {
					t.Fatalf("want a refusal with nothing written, got %v (written %v)", err, repo.created)
				}
				return
			}
			if err != nil || d.StrokeColor != tt.want {
				t.Fatalf("got %v, %v; want colour %q", d, err, tt.want)
			}
		})
	}
}
