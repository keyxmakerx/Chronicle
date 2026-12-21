package posts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// TestListPosts_GMOnlyContent pins that a visible post's GM-only parts reach
// the owner and Co-DMs but never players or Scribes.
func TestListPosts_GMOnlyContent(t *testing.T) {
	html := `<p>Public lore. <span data-secret="true">The duke is a vampire.</span></p>`
	entry := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[` +
		`{"type":"text","text":"Public lore. "},` +
		`{"type":"text","text":"The duke is a vampire.","marks":[{"type":"secret"}]}]}]}`)

	tests := []struct {
		name       string
		role       campaigns.Role
		wantSecret bool
	}{
		{"player", campaigns.RolePlayer, false},
		{"scribe sees what players see", campaigns.RoleScribe, false},
		{"owner", campaigns.RoleOwner, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(postsDmGrantService{posts: []Post{{ID: "p1", Name: "Lore", Entry: entry, EntryHTML: &html}}})
			h.SetEntityGate(postsDmGrantGate{campaignOf: map[string]string{"ent": "camp-1"}})

			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/campaigns/camp-1/entities/ent/posts", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "ent"}})
			c.Set("campaign_context", &campaigns.CampaignContext{
				Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role, IsMember: true,
			})
			auth.SetSession(c, &auth.Session{UserID: "u1"})

			if err := h.ListPosts(c); err != nil {
				t.Fatalf("ListPosts: %v", err)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "Public lore.") {
				t.Errorf("public text missing; body=%s", body)
			}
			want := 0
			if tt.wantSecret {
				want = 2 // once in entry, once in entryHtml
			}
			if got := strings.Count(body, "vampire"); got != want {
				t.Errorf("GM-only text appears %d times, want %d; body=%s", got, want, body)
			}
		})
	}
}

// TestRequirePostWrite pins that a Scribe writes only what they are served: a
// GM-only post reads as missing, and text with GM-only parts is not theirs to
// change, since their copy of it left those parts out.
func TestRequirePostWrite(t *testing.T) {
	secret := `<p>Lore. <span data-secret="true">The duke is a vampire.</span></p>`
	plain := `<p>Lore.</p>`
	named := `<p>Lore of <a data-mention-id="` + hiddenPage + `">The vampire duke</a>.</p>`
	scribe := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe}
	coDM := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe, IsDmGranted: true}

	tests := []struct {
		name        string
		cc          *campaigns.CampaignContext
		post        Post
		changesText bool
		want        int // 0 = allowed
	}{
		{"scribe edits plain text", scribe, Post{EntryHTML: &plain}, true, 0},
		{"scribe edits text with a secret", scribe, Post{EntryHTML: &secret}, true, http.StatusForbidden},
		{"scribe renames a post with a secret", scribe, Post{EntryHTML: &secret}, false, 0},
		{"scribe touches a GM-only post", scribe, Post{IsPrivate: true, EntryHTML: &plain}, false, http.StatusNotFound},
		{"co-dm edits text with a secret", coDM, Post{EntryHTML: &secret}, true, 0},
		{"co-dm touches a GM-only post", coDM, Post{IsPrivate: true}, true, 0},
		{"scribe edits text naming a page they can't open", scribe, Post{EntryHTML: &named}, true, http.StatusForbidden},
		{"co-dm edits text naming a hidden page", coDM, Post{EntryHTML: &named}, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.post
			h := NewHandler(nil)
			h.SetMentionHider(seesOnly{})
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPut, "/", nil), httptest.NewRecorder())
			err := h.requirePostWrite(c, tt.cc, &p, tt.changesText)
			if tt.want == 0 {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			assertAppError(t, err, tt.want)
		})
	}
}

const (
	hiddenPage  = "bbbbbbbb-0000-4000-8000-000000000001"
	visiblePage = "bbbbbbbb-0000-4000-8000-000000000002"
)

// seesOnly lets a reader open visiblePage and nothing else.
type seesOnly struct{}

func (seesOnly) HideUnviewableMentions(_ context.Context, _ string, _ int, _ string, texts ...*string) (int, error) {
	total := 0
	for _, t := range texts {
		if t != nil {
			var n int
			*t, n = sanitize.HideMentions(*t, func(id string) bool { return id == visiblePage })
			total += n
		}
	}
	return total, nil
}

// TestListPosts_HiddenMentions pins that a post served below the owner and
// Co-DMs names only pages its reader can open, in both of its forms, and
// that with no check wired every mention is hidden.
func TestListPosts_HiddenMentions(t *testing.T) {
	link := func(id string) string { return `{"type":"link","attrs":{"data-mention-id":"` + id + `"}}` }
	html := `<p>Ask <a data-mention-id="` + visiblePage + `">Bram</a> about <a data-mention-id="` + hiddenPage + `">The vampire duke</a>.</p>`
	entry := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[` +
		`{"type":"text","text":"Bram","marks":[` + link(visiblePage) + `]},` +
		`{"type":"text","text":"The vampire duke","marks":[` + link(hiddenPage) + `]}]}]}`)

	tests := []struct {
		name      string
		role      campaigns.Role
		hider     sanitize.MentionHider
		wantBram  int
		wantVamps int
	}{
		{"player", campaigns.RolePlayer, seesOnly{}, 2, 0},
		{"player, no check wired", campaigns.RolePlayer, nil, 0, 0},
		{"owner", campaigns.RoleOwner, seesOnly{}, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(postsDmGrantService{posts: []Post{{ID: "p1", Name: "Lore", Entry: entry, EntryHTML: &html}}})
			h.SetEntityGate(postsDmGrantGate{campaignOf: map[string]string{"ent": "camp-1"}})
			if tt.hider != nil {
				h.SetMentionHider(tt.hider)
			}
			e := echo.New()
			rec := httptest.NewRecorder()
			c := e.NewContext(httptest.NewRequest(http.MethodGet, "/campaigns/camp-1/entities/ent/posts", nil), rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "ent"}})
			c.Set("campaign_context", &campaigns.CampaignContext{
				Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role, IsMember: true,
			})
			auth.SetSession(c, &auth.Session{UserID: "u1"})
			if err := h.ListPosts(c); err != nil {
				t.Fatalf("ListPosts: %v", err)
			}
			body := rec.Body.String()
			if got := strings.Count(body, "Bram"); got != tt.wantBram {
				t.Errorf("visible page named %d times, want %d; body=%s", got, tt.wantBram, body)
			}
			if got := strings.Count(body, "vampire duke"); got != tt.wantVamps {
				t.Errorf("hidden page named %d times, want %d; body=%s", got, tt.wantVamps, body)
			}
			if tt.wantVamps == 0 && strings.Contains(body, hiddenPage) {
				t.Errorf("hidden page's id was served; body=%s", body)
			}
		})
	}
}

// storedPostService answers every save with the whole stored post, as the
// real service does.
type storedPostService struct {
	PostService
	stored *Post
}

func (s storedPostService) GetByID(context.Context, string) (*Post, error) { return s.stored, nil }
func (s storedPostService) Update(context.Context, string, UpdatePostRequest) (*Post, error) {
	p := *s.stored
	return &p, nil
}
func (s storedPostService) Create(context.Context, string, string, string, string, CreatePostRequest) (*Post, error) {
	p := *s.stored
	return &p, nil
}

// A save's answer is the copy a read would give: a Scribe's name-only save
// of a post with GM-only text must not hand that text back.
func TestPostSaveAnswer_GMOnlyContent(t *testing.T) {
	html := `<p>Public lore. <span data-secret="true">The duke is a vampire.</span></p>`
	entry := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[` +
		`{"type":"text","text":"Public lore. "},` +
		`{"type":"text","text":"The duke is a vampire.","marks":[{"type":"secret"}]}]}]}`)
	ops := map[string]func(*Handler, *echo.Context) error{
		"update": (*Handler).UpdatePost,
		"create": (*Handler).CreatePost,
	}
	for opName, op := range ops {
		for _, tt := range []struct {
			name       string
			role       campaigns.Role
			wantSecret bool
		}{
			{"scribe", campaigns.RoleScribe, false},
			{"owner", campaigns.RoleOwner, true},
		} {
			t.Run(opName+"/"+tt.name, func(t *testing.T) {
				h := NewHandler(storedPostService{stored: &Post{ID: "p1", EntityID: "ent", CampaignID: "camp-1", Name: "Lore", Entry: entry, EntryHTML: &html}})
				h.SetEntityGate(postsDmGrantGate{campaignOf: map[string]string{"ent": "camp-1"}})
				req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"Renamed"}`))
				rec := httptest.NewRecorder()
				c := echo.New().NewContext(req, rec)
				c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "ent"}, {Name: "pid", Value: "p1"}})
				c.Set("campaign_context", &campaigns.CampaignContext{
					Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role, IsMember: true,
				})
				auth.SetSession(c, &auth.Session{UserID: "u1"})
				if err := op(h, c); err != nil {
					t.Fatalf("%s: %v", opName, err)
				}
				if got := strings.Contains(rec.Body.String(), "vampire"); got != tt.wantSecret {
					t.Errorf("secret in answer = %v, want %v; body=%s", got, tt.wantSecret, rec.Body.String())
				}
			})
		}
	}
}

// oneService answers with a single stored post, however it is asked.
type oneService struct {
	postsDmGrantService
	post Post
}

func (s oneService) GetByID(context.Context, string) (*Post, error) {
	p := s.post
	return &p, nil
}

// TestGetPostText pins what the text editor is given to open: the body under
// the names it reads, a player copy marked locked for a writer who is served
// less than is stored, and nothing at all of a GM-only post.
func TestGetPostText(t *testing.T) {
	secret := `<p>Lore. <span data-secret="true">The duke is a vampire.</span></p>`
	entry := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[` +
		`{"type":"text","text":"Lore. "},{"type":"text","text":"The duke is a vampire.","marks":[{"type":"secret"}]}]}]}`)

	tests := []struct {
		name       string
		role       campaigns.Role
		private    bool
		wantStatus int
		wantSecret bool
		wantLocked bool
	}{
		{"owner", campaigns.RoleOwner, false, http.StatusOK, true, false},
		{"scribe", campaigns.RoleScribe, false, http.StatusOK, false, true},
		{"player", campaigns.RolePlayer, false, http.StatusOK, false, true},
		{"scribe asks for a GM-only post", campaigns.RoleScribe, true, http.StatusNotFound, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(oneService{post: Post{ID: "p1", EntityID: "ent", CampaignID: "camp-1", IsPrivate: tt.private, Entry: entry, EntryHTML: &secret}})
			h.SetEntityGate(postsDmGrantGate{campaignOf: map[string]string{"ent": "camp-1"}})
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "ent"}, {Name: "pid", Value: "p1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role, IsMember: true})
			auth.SetSession(c, &auth.Session{UserID: "u1"})

			err := h.GetPostText(c)
			if tt.wantStatus != http.StatusOK {
				assertAppError(t, err, tt.wantStatus)
				return
			}
			if err != nil {
				t.Fatalf("GetPostText: %v", err)
			}
			var got struct {
				Entry  map[string]any `json:"entry"`
				HTML   string         `json:"entry_html"`
				Locked bool           `json:"locked"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body %s: %v", rec.Body, err)
			}
			if !strings.Contains(got.HTML, "Lore.") || got.Entry["type"] != "doc" {
				t.Errorf("the text is missing: %s", rec.Body)
			}
			if has := strings.Contains(rec.Body.String(), "vampire"); has != tt.wantSecret {
				t.Errorf("GM-only text served = %v, want %v: %s", has, tt.wantSecret, rec.Body)
			}
			if got.Locked != tt.wantLocked {
				t.Errorf("locked = %v, want %v", got.Locked, tt.wantLocked)
			}
		})
	}
}

// TestOpenEntry pins that a body is kept as the document itself, however many
// times it arrives wrapped in a JSON string, and that nothing else is kept.
func TestOpenEntry(t *testing.T) {
	doc := `{"type":"doc"}`
	wrap := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"a document", doc, doc, false},
		{"as the editor sends it", wrap(doc), doc, false},
		{"wrapped twice", wrap(wrap(doc)), doc, false},
		{"null", `null`, "", false},
		{"empty string", `""`, "", false},
		{"an empty string wrapped past reason", wrap(wrap(wrap(""))), "", true},
		{"plain words", wrap("hello"), "", true},
		{"a list", `[1]`, "", true},
		{"wrapped past reason", wrap(wrap(wrap(wrap(doc)))), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := openEntry(json.RawMessage(tt.in))
			if (err != nil) != tt.wantErr || string(got) != tt.want {
				t.Errorf("openEntry = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
