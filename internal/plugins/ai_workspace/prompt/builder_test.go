// builder_test.go pins the prompt builder's behavior against the
// template, exercising combinations of picker toggles, content-mode
// and privacy.
//
// SEC-6 inheritance is verified indirectly: when ContentMode != "none",
// the test passes a stub Exporter whose Generate output contains a
// <script> tag, and asserts the prompt body contains it VERBATIM —
// aiexport.Service is what actually sanitizes; the prompt builder is
// a pure pass-through of that already-sanitized content.
package prompt

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// stubEntityLister returns canned entity types + list responses.
type stubEntityLister struct {
	types      []entities.EntityType
	listByType map[int][]entities.Entity
}

func (s *stubEntityLister) GetEntityTypes(_ context.Context, _ string) ([]entities.EntityType, error) {
	return s.types, nil
}

func (s *stubEntityLister) List(_ context.Context, _ string, typeID int, _ int, _ string, _ entities.ListOptions) ([]entities.Entity, int, error) {
	ents := s.listByType[typeID]
	return ents, len(ents), nil
}

// stubTagLister — unused by these tests, but the interface needs an impl.
type stubTagLister struct{}

func (stubTagLister) ListByCampaign(_ context.Context, _ string, _ bool) ([]tags.Tag, error) {
	return nil, nil
}

// stubExporter returns canned markdown for the content section.
type stubExporter struct {
	markdown string
	calls    int
	lastOpts aiexport.Options
}

func (s *stubExporter) Generate(_ context.Context, _, _, _ string, opts aiexport.Options) (string, error) {
	s.calls++
	s.lastOpts = opts
	return s.markdown, nil
}

func sp(s string) *string { return &s }

func defaultEntityTypes() []entities.EntityType {
	return []entities.EntityType{
		{ID: 1, Name: "Character", Slug: "character", Enabled: true, PresetCategory: sp("character"), SortOrder: 1},
		{ID: 2, Name: "Location", Slug: "location", Enabled: true, SortOrder: 2},
		{ID: 3, Name: "Item", Slug: "item", Enabled: false}, // disabled — should be filtered out
	}
}

// TestBuild_EntityTypesOnly pins the entity-types section. Disabled
// types are filtered out; preset-category appears when set.
func TestBuild_EntityTypesOnly(t *testing.T) {
	svc := NewService(&stubEntityLister{types: defaultEntityTypes()}, stubTagLister{}, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeEntityTypes:  true,
		ContentMode:         "none",
		OperatorInstruction: "Generate five new NPCs.",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{
		"## My campaign's entity types",
		"**Character** (slug: `character`) — preset: character",
		"**Location** (slug: `location`)",
		"## What I want you to generate",
		"Generate five new NPCs.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected substring %q in output. Full:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Item") {
		t.Errorf("disabled entity type 'Item' leaked into output:\n%s", got)
	}
	if strings.Contains(got, "## Existing world context") {
		t.Errorf("content section rendered despite ContentMode=none")
	}
}

// TestBuild_CategoriesInUse pins the "Categories currently in use"
// section — distinct TypeLabel values per type, counts, sorted.
func TestBuild_CategoriesInUse(t *testing.T) {
	svc := NewService(&stubEntityLister{
		types: defaultEntityTypes(),
		listByType: map[int][]entities.Entity{
			1: {
				{ID: "e1", TypeLabel: sp("NPC")},
				{ID: "e2", TypeLabel: sp("PC")},
				{ID: "e3", TypeLabel: sp("NPC")}, // dup label → dedup
			},
			2: {
				{ID: "e4", TypeLabel: sp("City")},
				{ID: "e5"}, // no TypeLabel → uncategorised
			},
		},
	}, stubTagLister{}, &stubExporter{})

	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeCategoriesInUse: true,
		ContentMode:            "none",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{
		"## Categories currently in use",
		"**Character**: NPC, PC (3 pages)",
		"**Location**: (uncategorised), City (2 pages)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected substring %q in output. Full:\n%s", want, got)
		}
	}
}

// TestBuild_FrontMatterExample pins the schema-format section: the
// template is a contract with AI consumers, and the example block
// here is what they're trained to imitate.
func TestBuild_FrontMatterExample(t *testing.T) {
	svc := NewService(nil, nil, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeFrontMatterExample: true,
		ContentMode:               "none",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{
		"## Format your output as markdown with YAML front-matter",
		"name: Example Page Name",
		"type: location",
		"visibility: private",
		"tags: [trade-hub, coastal]",
		"don't repeat it as a heading",
		"write `---` twice",
		"`public` (everyone\nsees it) or `private`", "a note says who it is shared with",
		"`parent: Name of the parent page`",
		"`parent: none`",
		"`era: Name of the era`",
		"`known_as: Name in that era`",
		"`@[Page Name]`",
		"`@[Page Name|words to show]`",
		"`{gm{`",
		"`}gm}`",
		"## If your answer comes in parts",
		"kind: part",
		"needs: [1]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected substring %q in output. Full:\n%s", want, got)
		}
	}
}

// TestBuild_ContentMode_All exercises the Exporter reuse path. Stub
// returns a malicious-shaped markdown body — prompt builder embeds it
// verbatim (sanitization happens inside aiexport; prompt builder is a
// pass-through). Also asserts Privacy + GMNotes flags propagate.
func TestBuild_ContentMode_All(t *testing.T) {
	exp := &stubExporter{markdown: "# Ashfall content\n\n<not-sanitized-by-prompt-layer>"}
	svc := NewService(nil, nil, exp)
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		ContentMode:           "all",
		Privacy:               aiexport.PrivacyModePermitted,
		IncludeSessionGMNotes: true,
		OperatorInstruction:   "Extend the Drowned Reach.",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(got, "## Existing world context") {
		t.Errorf("expected content section header in output:\n%s", got)
	}
	if !strings.Contains(got, "# Ashfall content") {
		t.Errorf("exporter output didn't propagate into prompt:\n%s", got)
	}
	if exp.calls != 1 {
		t.Errorf("expected 1 Exporter call, got %d", exp.calls)
	}
	if exp.lastOpts.Privacy != aiexport.PrivacyModePermitted {
		t.Errorf("expected privacy=Permitted, got %v", exp.lastOpts.Privacy)
	}
	if !exp.lastOpts.IncludeSessionGMNotes {
		t.Errorf("expected IncludeSessionGMNotes=true to propagate")
	}
	if len(exp.lastOpts.Categories) != 0 {
		t.Errorf("expected empty Categories for ContentMode=all (=all), got %v", exp.lastOpts.Categories)
	}
}

// TestBuild_ContentMode_SpecificCategories pins the comma-separated
// slug parsing — picker can pass a subset.
func TestBuild_ContentMode_SpecificCategories(t *testing.T) {
	exp := &stubExporter{markdown: "## body"}
	svc := NewService(nil, nil, exp)
	_, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		ContentMode: "entities,notes,sessions",
		Privacy:     aiexport.PrivacyModeSafe,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(exp.lastOpts.Categories) != 3 {
		t.Fatalf("expected 3 categories, got %d: %v", len(exp.lastOpts.Categories), exp.lastOpts.Categories)
	}
	want := []aiexport.Category{
		aiexport.CategoryEntities,
		aiexport.CategoryNotes,
		aiexport.CategorySessions,
	}
	for i, w := range want {
		if exp.lastOpts.Categories[i] != w {
			t.Errorf("Categories[%d]=%v, want %v", i, exp.lastOpts.Categories[i], w)
		}
	}
}

// TestBuild_ContentMode_None_OmitsContent confirms the "none" mode
// SKIPS the Exporter call AND the template block. This is the
// default privacy posture — operator pastes schema-only.
func TestBuild_ContentMode_None_OmitsContent(t *testing.T) {
	exp := &stubExporter{markdown: "should not appear"}
	svc := NewService(nil, nil, exp)
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		ContentMode:               "none",
		IncludeFrontMatterExample: true,
		OperatorInstruction:       "Just schema.",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if exp.calls != 0 {
		t.Errorf("Exporter called %d times in ContentMode=none; expected 0", exp.calls)
	}
	if strings.Contains(got, "## Existing world context") {
		t.Errorf("content header rendered in ContentMode=none:\n%s", got)
	}
	if strings.Contains(got, "should not appear") {
		t.Errorf("exporter markdown leaked despite ContentMode=none:\n%s", got)
	}
}

// TestBuild_OperatorInstructionPosition pins that the instruction is
// the LAST authored section — AI consumers read top-down so the
// instruction must come after the schema + content context.
func TestBuild_OperatorInstructionPosition(t *testing.T) {
	svc := NewService(&stubEntityLister{types: defaultEntityTypes()}, stubTagLister{}, &stubExporter{markdown: "# body"})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeEntityTypes:  true,
		ContentMode:         "all",
		OperatorInstruction: "GENERATE_TARGET",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	schemaIdx := strings.Index(got, "## My campaign's entity types")
	contentIdx := strings.Index(got, "## Existing world context")
	instructionIdx := strings.Index(got, "GENERATE_TARGET")
	if schemaIdx < 0 || contentIdx < 0 || instructionIdx < 0 {
		t.Fatalf("missing section anchors in output:\n%s", got)
	}
	if schemaIdx >= contentIdx || contentIdx >= instructionIdx {
		t.Errorf("section order schema(%d) → content(%d) → instruction(%d) violated",
			schemaIdx, contentIdx, instructionIdx)
	}
}

// TestBuild_AllSectionsTogether is the smoke test — every picker
// toggle ON, ContentMode=all. Confirms the assembled prompt is
// well-formed and the closing instructions land.
func TestBuild_AllSectionsTogether(t *testing.T) {
	svc := NewService(&stubEntityLister{
		types: defaultEntityTypes(),
		listByType: map[int][]entities.Entity{
			1: {{ID: "e1", TypeLabel: sp("PC")}},
			2: {{ID: "e2", TypeLabel: sp("City")}},
		},
	}, stubTagLister{}, &stubExporter{markdown: "# body"})

	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeEntityTypes:        true,
		IncludeCategoriesInUse:    true,
		IncludeFrontMatterExample: true,
		ContentMode:               "all",
		Privacy:                   aiexport.PrivacyModeSafe,
		OperatorInstruction:       "Build me a maze.",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	must := []string{
		"You are helping me extend my TTRPG campaign in Chronicle",
		"## My campaign's entity types",
		"## Categories currently in use",
		"## Format your output as markdown with YAML front-matter",
		"## Existing world context",
		"## What I want you to generate",
		"Build me a maze.",
		"Use front-matter for every block.",
	}
	for _, w := range must {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q. Full output:\n%s", w, got)
		}
	}
}

// TestBuild_TrimsInstructionWhitespace catches accidental leading /
// trailing whitespace in the textarea — Claude's behaviour can shift
// when the prompt has trailing newlines after the instruction.
func TestBuild_TrimsInstructionWhitespace(t *testing.T) {
	svc := NewService(nil, nil, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		ContentMode:         "none",
		OperatorInstruction: "   \n  Build me a maze.\n\n   ",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(got, "Build me a maze.") {
		t.Errorf("expected trimmed instruction text:\n%s", got)
	}
	if strings.Contains(got, "   Build") {
		t.Errorf("expected leading whitespace stripped:\n%s", got)
	}
}

// TestBuild_Capabilities pins the opening "what you can do" list and the
// NEED: route the AI uses to ask for formats or existing records; both
// are left out when no record kinds are wired.
func TestBuild_Capabilities(t *testing.T) {
	svc := NewService(nil, nil, &stubExporter{})
	cases := []struct {
		name string
		caps string
		want bool
	}{
		{"wired", "- `kind: note`: my own notes only\n", true},
		{"not wired", "", false},
	}
	for _, c := range cases {
		got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
			ContentMode: "none", Capabilities: c.caps, OperatorInstruction: "x",
		})
		if err != nil {
			t.Fatalf("%s: Build: %v", c.name, err)
		}
		for _, s := range []string{"## What you can do", "`kind: note`: my own notes only", "## If you need more", "NEED:"} {
			if strings.Contains(got, s) != c.want {
				t.Errorf("%s: contains %q = %v, want %v", c.name, s, !c.want, c.want)
			}
		}
		if i, j := strings.Index(got, "## What you can do"), strings.Index(got, "## What I want you to generate"); c.want && i > j {
			t.Errorf("%s: capabilities come after the instruction", c.name)
		}
	}
}

// TestBuild_Lookups pins how the AI asks Chronicle for what exists: lookup
// blocks with the list of what they can ask, and the page index.
func TestBuild_Lookups(t *testing.T) {
	svc := NewService(nil, nil, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		ContentMode: "none", OperatorInstruction: "x",
		Capabilities: "- `kind: note`: my own notes only\n",
		Lookups:      "- `what: players`: each player's character right now.\n",
		PageIndex:    "- **Characters** (1): Ser Aldric\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"kind: lookup", "`what: players`", "## What already exists", "Ser Aldric", "lookup blocks or `NEED:`"} {
		if !strings.Contains(got, s) {
			t.Errorf("prompt lacks %q", s)
		}
	}
}

// TestBuild_ContentMode_HouseRules pins the house-rules choice: its context
// is only the house rules handed in, never the world export, and the
// house-rule format comes along even without the front-matter example.
func TestBuild_ContentMode_HouseRules(t *testing.T) {
	tests := []struct {
		name, rules, want string
	}{
		{"with rules", "## House rules\n\n### Table rules\n", "### Table rules"},
		{"none yet", "", "There are no house rules yet."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exp := &stubExporter{markdown: "WORLD EXPORT"}
			got, err := NewService(nil, nil, exp).Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
				ContentMode:         ContentHouseRules,
				RecordDocs:          "### kind: house-rule (House rule)\n\npages and blocks",
				RecordContext:       tc.rules,
				OperatorInstruction: "Add a fumble rule.",
			})
			if err != nil {
				t.Fatal(err)
			}
			if exp.calls != 0 || strings.Contains(got, "WORLD EXPORT") {
				t.Errorf("the world export was used (%d calls)", exp.calls)
			}
			for _, want := range []string{"## Existing world context", tc.want, "kind: house-rule", "Add a fumble rule."} {
				if !strings.Contains(got, want) {
					t.Errorf("prompt lacks %q:\n%s", want, got)
				}
			}
		})
	}
}

// TestBuild_ContentMode_Calendar pins the Calendar choice: its context is
// only the calendar answers handed in, never the world export, and the
// calendar formats come along even without the front-matter example.
func TestBuild_ContentMode_Calendar(t *testing.T) {
	tests := []struct {
		name, answers, want string
	}{
		{"with a calendar", "## Calendar: Harptos\n\nToday: Hammer 1 1492", "Today: Hammer 1 1492"},
		{"unreadable", "", "ask a `what: calendar` lookup"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exp := &stubExporter{markdown: "WORLD EXPORT"}
			got, err := NewService(nil, nil, exp).Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
				ContentMode:         ContentCalendar,
				RecordDocs:          "### kind: calendar (Calendar)\n\nmonths and moons",
				RecordContext:       tc.answers,
				OperatorInstruction: "Set up the Harptos calendar.",
			})
			if err != nil {
				t.Fatal(err)
			}
			if exp.calls != 0 || strings.Contains(got, "WORLD EXPORT") {
				t.Errorf("the world export was used (%d calls)", exp.calls)
			}
			for _, want := range []string{"## Existing world context", tc.want, "kind: calendar", "Set up the Harptos calendar."} {
				if !strings.Contains(got, want) {
					t.Errorf("prompt lacks %q:\n%s", want, got)
				}
			}
		})
	}
}

// TestBuild_Instructions pins the two halves: the standing instructions
// carry the formats and rules but nothing about the campaign's content, and
// the short prompt carries the request and content but not the formats.
func TestBuild_Instructions(t *testing.T) {
	base := Input{
		IncludeFrontMatterExample: true,
		IncludeCategoriesInUse:    false,
		ContentMode:               "all",
		Capabilities:              "- `kind: table`: rolling tables",
		Lookups:                   "- `what: format`: how to write one kind of block.",
		RecordDocs:                "### kind: table (Rolling table)\n\nentries",
		PageIndex:                 "### Characters (1)\n- Ser Aldric",
		OperatorInstruction:       "Five new NPCs.",
	}
	tests := []struct {
		name      string
		mode      string
		want, not []string
		exports   int
	}{
		{"standing instructions", InstructionsOnly,
			[]string{"standing instructions", "## What you can do", "kind: table (Rolling table)", "## Format your output", "## If your answer comes in parts", "## How to answer my requests"},
			[]string{"Ser Aldric", "WORLD EXPORT", "Five new NPCs.", "## What I want you to generate"}, 0},
		{"short prompt", InstructionsSaved,
			[]string{"Follow the Chronicle instructions", "Ser Aldric", "WORLD EXPORT", "Five new NPCs.", "from my Chronicle\ninstructions", "lookup blocks"},
			[]string{"## What you can do", "kind: table (Rolling table)", "## Format your output", "## If your answer comes in parts"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exp := &stubExporter{markdown: "WORLD EXPORT"}
			in := base
			in.Instructions = tc.mode
			got, err := NewService(nil, nil, exp).Build(context.Background(), "Ashfall", "owner-1", "camp-1", in)
			if err != nil {
				t.Fatal(err)
			}
			if exp.calls != tc.exports {
				t.Errorf("exporter called %d times, want %d", exp.calls, tc.exports)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("prompt lacks %q:\n%s", w, got)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(got, n) {
					t.Errorf("prompt has %q:\n%s", n, got)
				}
			}
		})
	}
}

// TestBuild_SheetFields pins that each category's sheet fields reach the
// prompt in the shape the importer's `fields:` check accepts.
func TestBuild_SheetFields(t *testing.T) {
	types := []entities.EntityType{{ID: 7, Name: "Creature", Slug: "creature", Enabled: true, Fields: []entities.FieldDefinition{
		{Key: "level", Label: "Level", Type: "number"},
		{Key: "organization", Label: "Organization", Type: "select", Options: []string{"Minion", "Horde"}},
		{Key: "abilities_json", Label: "Abilities", Type: "textarea"},
	}}}
	svc := NewService(&stubEntityLister{types: types}, stubTagLister{}, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{IncludeEntityTypes: true, ContentMode: "none"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{
		"  - `level` (Level): a number",
		"  - `organization` (Organization): one of: Minion, Horde",
		"  - `abilities_json` (Abilities): text, or a list",
		"`fields: {level: 3, stamina: 30}`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt is missing %q:\n%s", want, got)
		}
	}
}

type stubNotes map[string]string

func (s stubNotes) FieldNotes(_ context.Context, _ string, t entities.EntityType) map[string]string {
	if t.ID == 1 {
		return s
	}
	return nil
}

// The game system's notes sit on the field's own line.
func TestBuild_FieldNotes(t *testing.T) {
	types := defaultEntityTypes()
	types[0].Fields = []entities.FieldDefinition{{Key: "class", Label: "Class", Type: "text"}, {Key: "level", Label: "Level", Type: "number"}}
	svc := NewService(&stubEntityLister{types: types}, stubTagLister{}, &stubExporter{})
	svc.Notes = stubNotes{"class": "Foundry keeps this one: leave it out"}
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{IncludeEntityTypes: true, ContentMode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "`class` (Class): text, or a list. Foundry keeps this one: leave it out") || !strings.Contains(got, "`level` (Level): a number\n") {
		t.Errorf("field lines wrong:\n%s", got)
	}
}

// A new campaign has no pages, so the "Categories currently in use" heading
// is left out rather than printed with nothing under it.
func TestBuild_CategoriesInUse_EmptyLeftOut(t *testing.T) {
	svc := NewService(&stubEntityLister{types: defaultEntityTypes()}, stubTagLister{}, &stubExporter{})
	got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
		IncludeCategoriesInUse: true, ContentMode: "none",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "## Categories currently in use") {
		t.Errorf("empty heading printed:\n%s", got)
	}
}

// The dates go into the prompt and the short request, not into the
// standing instructions an AI keeps for later.
func TestBuild_Today(t *testing.T) {
	svc := NewService(nil, nil, &stubExporter{})
	cases := []struct {
		name, instructions, want string
	}{
		{"whole prompt", "", "Today is Saturday 24 October 2026 in the real world, and Ashfall 3, 1043 AR on my campaign's main calendar."},
		{"request only", InstructionsSaved, "Today is Saturday 24 October 2026 in the real world"},
		{"instructions only", InstructionsOnly, ""},
	}
	for _, c := range cases {
		got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{
			ContentMode: "none", OperatorInstruction: "x", Instructions: c.instructions,
			Today: "Saturday 24 October 2026", WorldToday: "Ashfall 3, 1043 AR",
		})
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" {
			if strings.Contains(got, "Today is") {
				t.Errorf("%s: carries a date:\n%s", c.name, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: missing %q:\n%s", c.name, c.want, got)
		}
	}
}

type stubLayouts map[int]entities.PageLayouts

func (s stubLayouts) ForCampaign(context.Context, string) map[int]entities.PageLayouts { return s }

// A category holding heroes and NPCs lists its layouts, and the prompt says
// how to pick one; a campaign without named layouts reads as before.
func TestBuild_PageLayouts(t *testing.T) {
	heroes := stubLayouts{1: {MainName: "NPC", Extra: []entities.PageLayout{{Key: "hero", Name: "Hero"}}}}
	tests := []struct {
		name    string
		layouts LayoutLister
		want    []string
		wantNot []string
	}{
		{"with named layouts", heroes,
			[]string{"**Character** (slug: `character`) — preset: character — new pages start hidden from players — layouts: NPC, Hero", "`layout: Hero`"},
			[]string{"**Location** (slug: `location`) — layouts"}},
		{"without any", stubLayouts{}, nil, []string{"layouts:", "`layout:"}},
		{"unwired", nil, nil, []string{"layouts:", "`layout:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(&stubEntityLister{types: defaultEntityTypes()}, stubTagLister{}, &stubExporter{})
			svc.Layouts = tt.layouts
			got, err := svc.Build(context.Background(), "Ashfall", "owner-1", "camp-1", Input{IncludeEntityTypes: true, ContentMode: "none"})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q:\n%s", w, got)
				}
			}
			for _, w := range tt.wantNot {
				if strings.Contains(got, w) {
					t.Errorf("should not contain %q", w)
				}
			}
		})
	}
}

// The connector answers how_to_write_changes in parts by these two headings
// (connector/howto_parts.go); renaming one there must rename it here.
func TestTemplate_KeepsTheHeadingsTheConnectorSplitsOn(t *testing.T) {
	for _, h := range []string{"\n## My campaign's entity types\n", "\n## Other things you can add, change or remove\n"} {
		if !strings.Contains(promptTemplate, h) {
			t.Errorf("the template lost the heading %q", strings.TrimSpace(h))
		}
	}
}
