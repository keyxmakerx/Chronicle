package app

import (
	"context"
	"sort"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar/calendarai"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/cutscenes"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/herothreads"
	"github.com/keyxmakerx/chronicle/internal/plugins/history"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/pageblocks"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
	"github.com/keyxmakerx/chronicle/internal/plugins/quests"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolltables"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/plugins/systemstate"
	"github.com/keyxmakerx/chronicle/internal/plugins/timeline"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	"github.com/keyxmakerx/chronicle/internal/plugins/transformations"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// aiDeps is what AI Import's record kinds and lookups are built from. A
// plugin service is nil while its plugin is degraded; the derived fields are
// filled by newAIDeps.
type aiDeps struct {
	// AuditLog writes a campaign audit entry; nil while there is no audit
	// service, and then the kinds that use it record nothing.
	AuditLog        func(ctx context.Context, campaignID, userID, action string, details map[string]any)
	Calendar        calendar.CalendarService
	Campaigns       campaigns.CampaignService
	CharacterChoice systems.CharacterChoiceService
	DMScreen        dmscreen.Service
	Drawings        maps.DrawingService
	Encounters      encounters.Service
	Entities        entities.EntityService
	FieldRules      fieldrules.Service
	Folders         entities.FolderService
	Health          *database.PluginHealthRegistry
	Hexes           maps.HexService
	Maps            maps.MapService
	Notes           notes.NoteService
	PlayerNotes     entity_notes.Service
	NoteAccess      records.NoteAccessAPI // nil while the plugin's own tables are degraded
	Addons          aiAddonChecker        // which add-ons a campaign has on
	AddonLister     campaigns.AddonLister // the picker's view of them, for the game system
	PageBlocks      pageblocks.Service
	Quests          quests.QuestService // nil while the quests plugin is degraded
	Boards          quests.BoardService
	Relations       relations.RelationService
	RollTables      rolltables.Service
	Sessions        sessions.SessionService
	SystemEntries   systems.SystemEntryService
	ChoiceRules     systems.ChoiceRuleService
	Systems         *systems.SystemHandler
	Tags            tags.TagService
	PageLayouts     entities.PageLayoutService       // nil while its tables are degraded
	SavedLayouts    entities.LayoutPresetService     // nil while its tables are degraded
	PageTemplates   entities.ContentTemplateService  // nil while its tables are degraded
	PageTests       pagetests.Service                // nil while the Tests block is degraded
	Trackers        trackers.Service                 // nil while the Trackers block is degraded
	FoundryMonsters syncapi.FoundryMonsterRepository // nil while syncapi's tables are degraded
	FoundryMatcher  *syncapi.FoundryMatcher          // with FoundryMonsters; nil leaves matches out
	FoundryScenes   records.FoundryScenesAPI         // nil while the sync API is degraded
	AIAsks          aiAskLister                      // nil while the AI connector's tables are degraded
	ArmoryRequests  dmscreen.RequestSource           // stash and buy requests, as the DM Screen lists them
	ItemLooks       records.ItemLooksAPI             // nil while the item looks table is degraded
	Crafting        records.CraftingAPI              // nil while crafting is degraded
	ShopLooks       records.ShopLooksAPI             // nil while the armory is degraded
	Carried         records.CarriedAPI               // the Armory's give and take for carried items; nil writes relations
	Layers          transformations.Service          // nil while the transformations plugin is degraded
	Designs         records.DesignsAPI               // nil while the designs plugin is degraded
	Decks           decks.Service                    // nil while the decks plugin is degraded
	Cutscenes       cutscenes.Service                // nil while the cutscenes plugin is degraded
	PageCards       entities.PageCards               // names the heroes' pages for the hero threads' lookup
	Mysteries       mysteries.Service                // nil while the mysteries plugin is degraded
	HeroThreads     herothreads.Service              // nil while the hero threads plugin is degraded
	WorldTurn       worldturn.Service                // nil while the world turn plugin is degraded
	Workshop        homebrew.Service                 // nil while the homebrew plugin is degraded
	Timelines       timeline.TimelineService         // nil while the timeline plugin is degraded
	LookDrafts      campaigns.CustomizeDraftService  // the owner's unpublished Customize draft; nil in tests
	SystemState     systemstate.Service              // nil while the system state plugin is degraded
	FieldSwitch     records.CategorySwitchAPI        // a game system's one-time field switch; nil without one
	TokenPictures   records.TokenPictureAPI          // pictures a token may name by id; nil without the AI connector
	// AccountZone is a user's account time zone, "" when unset; nil in tests.
	AccountZone func(ctx context.Context, userID string) string

	// Derived once and shared by several kinds and the lookups.
	Rolls      calendarai.EventRollAPI      // the calendar's roll half; nil without one
	Places     calendar.PlaceWeatherService // the calendar's weather by place; nil without it
	Tables     records.TableKind
	HouseRules *records.HouseRuleKind
	Homebrew   records.HomebrewAPI       // nil while field rules are degraded
	Nights     *sessions.AIGameNights    // the game nights' own AI part
	LayersAI   *transformations.AILayers // the transformations' own AI part; nil without the plugin
	DecksAI    *decks.AI                 // the card decks' own AI part; nil without the plugin
	CutsAI     *cutscenes.AI             // the cut scenes' own AI part; nil without the plugin
	plansAI
	WorkshopAI *homebrew.AI // the Homebrew Workshop's own AI part; nil without the plugin
	HistoryAI  *history.AI  // save points' own AI part; nil while the history schema is unhealthy
	// SheetHistory is each page's kept sheet changes; nil while its schema
	// is unhealthy.
	SheetHistory *entities.SheetHistoryService
	// FightLog is the fights that have been played; nil while the
	// encounters plugin is degraded. RollLog is the roll log; nil while the
	// rolls plugin is degraded.
	FightLog   encounters.FightRecordService
	RollLog    rolls.Service
	CalLookups *calendarai.Lookups // the calendar's own lookups
	PageMaps   records.PageMapsAPI // nil while page blocks are degraded
	Tests      records.TestsAPI    // nil without the Tests block
	Monsters   records.FoundryMonstersAPI
}

// newAIDeps fills the derived fields from the services.
func newAIDeps(d aiDeps) *aiDeps {
	if rs, ok := d.Calendar.(calendar.EventRollService); ok {
		d.Rolls = rs
	}
	if pw, ok := d.Calendar.(calendar.PlaceWeatherService); ok {
		d.Places = pw
	}
	d.Tables = records.TableKind{Svc: aiRollTablesAdapter{d.RollTables}}
	campaignsSvc := d.Campaigns
	hub := d.AddonLister
	d.HouseRules = &records.HouseRuleKind{Book: d.Systems, SystemOf: func(ctx context.Context, campaignID string) string {
		c, err := campaignsSvc.GetByID(ctx, campaignID)
		if err != nil {
			return ""
		}
		// The picker's rule, so a campaign whose system was only ever switched
		// on as an add-on still has its rulebook.
		return campaigns.CampaignSystemID(ctx, hub, c)
	}}
	if d.FieldRules != nil {
		d.Homebrew = aiHomebrewAdapter{svc: d.FieldRules}
	}
	d.Nights = sessions.NewAIGameNights(d.Sessions, d.Campaigns, d.AccountZone, aiexport.RecapMarkdown)
	if d.Layers != nil {
		addons := d.Addons
		d.LayersAI = transformations.NewAILayers(d.Layers, aiLayerPages{pages: d.Entities}, func(ctx context.Context, campaignID string) bool {
			on, err := addons.IsEnabledForCampaign(ctx, campaignID, transformations.AddonSlug)
			return err == nil && on
		})
	}
	if d.Decks != nil {
		addons := d.Addons
		d.DecksAI = decks.NewAI(d.Decks, aiLayerPages{pages: d.Entities}, func(ctx context.Context, campaignID string) bool {
			on, err := addons.IsEnabledForCampaign(ctx, campaignID, decks.AddonSlug)
			return err == nil && on
		})
	}
	if d.Cutscenes != nil {
		addons := d.Addons
		d.CutsAI = cutscenes.NewAI(d.Cutscenes, func(ctx context.Context, campaignID string) bool {
			on, err := addons.IsEnabledForCampaign(ctx, campaignID, cutscenes.AddonSlug)
			return err == nil && on
		})
	}
	if d.Workshop != nil {
		d.WorkshopAI = homebrew.NewAI(d.Workshop)
	}
	d.plansAI = newPlansAI(&d)
	d.CalLookups = &calendarai.Lookups{Cal: d.Calendar, Weather: d.Calendar, Rolls: d.Rolls, Tiers: d.Campaigns, Places: d.Places}
	if d.PageBlocks != nil {
		d.PageMaps = aiPageMapsAdapter{svc: d.PageBlocks}
	}
	if d.PageTests != nil {
		d.Tests = aiTestsAdapter{svc: d.PageTests}
	}
	if d.FoundryMonsters != nil {
		d.Monsters = aiFoundryMonstersAdapter{repo: d.FoundryMonsters, matcher: d.FoundryMatcher}
	}
	return &d
}

// aiKindSource is one feature's record kinds. Rank places them in the
// prompt: lower comes first, and equal ranks keep registration order.
type aiKindSource struct {
	Rank  int
	Kinds func(d *aiDeps) []records.Kind
}

// aiKindSources is filled from init, so a new kind adds a file with its own
// addAIKinds call instead of editing RegisterRoutes or a shared list. Pick a
// rank between the neighbours it should sit with in the prompt.
var aiKindSources []aiKindSource

func addAIKinds(rank int, kinds func(d *aiDeps) []records.Kind) {
	aiKindSources = append(aiKindSources, aiKindSource{Rank: rank, Kinds: kinds})
}

// aiKinds lists every source's kinds in rank order. A source returns nil
// while its plugin is degraded, so its blocks are refused at review.
func aiKinds(d *aiDeps) []records.Kind {
	sources := append([]aiKindSource(nil), aiKindSources...)
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].Rank < sources[j].Rank })
	var out []records.Kind
	for _, s := range sources {
		out = append(out, s.Kinds(d)...)
	}
	return out
}

// aiLookups is the read-only lookups an AI may ask for.
func aiLookups(d *aiDeps, reg *records.Registry) *records.Lookups {
	l := &records.Lookups{
		Folders:    aiFolderNames{folders: d.Folders},
		FolderTree: aiFoldersAdapter{folders: d.Folders, types: d.Entities},
		Maps:       aiMapsAdapter{d.Maps},
		Hexes:      aiHexMapAdapter{maps: d.Maps, hexes: d.Hexes},
		Roads:      aiRoadAdapter{drawings: d.Drawings},
		Pages:      d.Entities,
		Rels:       d.Relations,
		Notes:      d.Notes,
		Rules:      d.HouseRules,
		Entries:    aiSystemEntriesAdapter{choices: d.CharacterChoice, rules: d.ChoiceRules},
		Party:      &aiPartyAdapter{screen: d.DMScreen, types: d.Entities, nights: d.Sessions, members: d.Campaigns},
		Tags:       d.Tags,
		Plugged:    d.plugged(),
		Kinds:      reg,
		PageMaps:   d.PageMaps,
		Aliases:    d.Entities,
		Menu:       aiMenuAdapter{campaigns: d.Campaigns, types: d.Entities},
		Tests:      d.Tests,
		Monsters:   d.Monsters,
	}
	if d.Trackers != nil {
		l.Trackers = aiTrackersAdapter{svc: d.Trackers, ents: d.Entities}
	}
	if d.Encounters != nil {
		l.Encounters = aiEncountersAdapter{svc: d.Encounters}
	}
	if d.Health.IsHealthy(rolltables.PluginSlug) {
		l.Tables = d.Tables.Svc
	}
	if d.Notes != nil {
		l.Journal = aiJournalAdapter{notes: d.Notes, members: d.Campaigns, players: d.PlayerNotes, addons: d.Addons, pages: d.Entities}
		l.NoteAccess = d.NoteAccess
	}
	if d.PageLayouts != nil {
		l.Layouts = d.PageLayouts
	}
	if d.FoundryScenes != nil {
		l.Scenes = d.FoundryScenes
	}
	l.Homes = &records.HomeKind{Svc: aiHomeAdapter{campaigns: d.Campaigns}, Pages: d.Entities}
	l.Waiting = aiWaitingAdapter{asks: d.AIAsks, entries: d.SystemEntries, members: d.Campaigns, requests: d.ArmoryRequests, picks: d.ChoiceRules}
	if d.ItemLooks != nil {
		l.Looks = d.ItemLooks
	}
	if d.Quests != nil && d.Boards != nil {
		l.Quests = aiQuestsAdapter{quests: d.Quests, boards: d.Boards, types: d.Entities}
	}
	if d.Crafting != nil {
		l.Crafting = d.Crafting
	}
	if d.ShopLooks != nil {
		l.Shops = d.ShopLooks
	}
	if pay, ok := d.Carried.(records.ShopPayAPI); ok {
		l.Pay = pay
	}
	if cp, ok := d.Carried.(records.CopiesAPI); ok {
		l.Copies = cp
	}
	if c, ok := d.Entities.(records.CompanionsAPI); ok {
		l.Companions = c
	}
	return l
}

// plugged are the lookups features bring themselves, in the prompt's order.
func (d *aiDeps) plugged() []aiplug.Lookup {
	out := append(d.CalLookups.All(), d.Nights)
	out = append(out, d.coverageLookups()...)
	if d.Designs != nil {
		out = append(out, records.DesignsLookup{Svc: d.Designs, Owners: aiMenuAdapter{campaigns: d.Campaigns, types: d.Entities}})
		if g, ok := d.Designs.(records.GalleryAPI); ok {
			out = append(out, records.GalleryLookup{Svc: g, Owners: aiMenuAdapter{campaigns: d.Campaigns, types: d.Entities}})
		}
	}
	templates := records.LayoutsLookup{Svc: d.layouts(), Homes: d.categoryHomes()}
	if svc := d.savedLayouts(); svc != nil {
		templates.Saved = svc
	}
	if svc := d.pageTemplates(); svc != nil {
		templates.Templates = svc
	}
	out = append(out, templates, d.look())
	if d.LayersAI != nil {
		out = append(out, d.LayersAI)
	}
	if d.DecksAI != nil {
		out = append(out, d.DecksAI.Lookup())
	}
	if d.CutsAI != nil {
		out = append(out, d.CutsAI.Lookup())
	}
	if d.WorkshopAI != nil {
		out = append(out, d.WorkshopAI)
	}
	out = append(out, d.lookups()...)
	if d.HistoryAI != nil {
		out = append(out, d.HistoryAI.Lookup())
	}
	if d.SheetHistory != nil {
		members := d.Campaigns
		out = append(out, entities.NewAISheetHistory(d.Entities, d.SheetHistory, func(ctx context.Context, campaignID, userID string) (campaigns.Role, error) {
			m, err := members.GetMember(ctx, campaignID, userID)
			if err != nil {
				return 0, err
			}
			if m == nil {
				return 0, apperror.NewNotFound("not a member of this campaign")
			}
			return m.Role, nil
		}))
	}
	if d.FightLog != nil {
		out = append(out, encounters.NewAIFights(d.FightLog).WithNightZone(nightZone(d.Sessions)))
	}
	if d.RollLog != nil {
		out = append(out, rolls.NewAIRolls(d.RollLog).WithNightZone(nightZone(d.Sessions)))
	}
	if d.SystemState != nil {
		out = append(out, systemstate.NewAIPageState(d.SystemState, aiEnabledSystem{systems: d.Systems}))
	}
	return out
}

// aiEnabledSystem names the campaign's game system for the page-state
// lookup; "" when none is on or the systems handler is absent.
type aiEnabledSystem struct{ systems *systems.SystemHandler }

func (a aiEnabledSystem) EnabledSystemID(ctx context.Context, campaignID string) string {
	if a.systems == nil {
		return ""
	}
	sys := a.systems.EnabledSystem(ctx, campaignID)
	if sys == nil {
		return ""
	}
	return sys.Info().ID
}

// Transformations follow the game nights and tags.
func init() {
	addAIKinds(185, func(d *aiDeps) []records.Kind {
		if d.LayersAI == nil {
			return nil
		}
		return []records.Kind{d.LayersAI}
	})
}

// Workshop recipes follow the transformations they can wire.
func init() {
	addAIKinds(186, func(d *aiDeps) []records.Kind {
		if d.WorkshopAI == nil {
			return nil
		}
		return []records.Kind{d.WorkshopAI}
	})
}

// Card decks follow crafting and sit before the item looks.
func init() {
	addAIKinds(195, func(d *aiDeps) []records.Kind {
		if d.DecksAI == nil {
			return nil
		}
		return d.DecksAI.Kinds()
	})
}

// Cut scenes follow card decks.
func init() {
	addAIKinds(196, func(d *aiDeps) []records.Kind {
		if d.CutsAI == nil {
			return nil
		}
		return d.CutsAI.Kinds()
	})
}

// Companions follow the page maps: a tie is between two pages that exist.
func init() {
	addAIKinds(212, func(d *aiDeps) []records.Kind {
		svc, ok := d.Entities.(entities.CompanionService)
		if !ok || !svc.CompanionsAvailable() {
			return nil
		}
		return []records.Kind{entities.NewAICompanion(d.Entities, svc)}
	})
}

// Save points follow the page maps and sit before the generator: making one
// copies the whole campaign, so it is the rarest row in a paste.
func init() {
	addAIKinds(215, func(d *aiDeps) []records.Kind {
		if d.HistoryAI == nil {
			return nil
		}
		return []records.Kind{d.HistoryAI.Kind()}
	})
}

// aiLayerPages finds a hero's page by the name an AI wrote; the
// transformations service then applies the page's own view and edit rules.
type aiLayerPages struct{ pages entities.EntityService }

// Slug implements aiplug.PageFinder.
func (aiLayerPages) Slug(name string) string { return entities.Slugify(name) }

func (p aiLayerPages) FindPage(ctx context.Context, campaignID, name string) (string, string, bool, error) {
	e, err := p.pages.GetBySlug(ctx, campaignID, entities.Slugify(name))
	if err != nil {
		if apperror.SafeCode(err) == 404 {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	if e == nil || e.CampaignID != campaignID {
		return "", "", false, nil
	}
	return e.ID, e.Name, true, nil
}

// The kinds that existed before kinds registered themselves, in their prompt
// order. Ranks step by 10 so a new kind can sit between any two.
func init() {
	addAIKinds(10, func(d *aiDeps) []records.Kind {
		// A calendar block's `moves` switches a moon through the moon mark
		// half of the same service; without it the block refuses `moves`.
		var marks calendar.MoonMarkService
		if ms, ok := d.Calendar.(calendar.MoonMarkService); ok {
			marks = ms
		}
		return []records.Kind{
			calendarai.CalendarKind{Svc: d.Calendar, Pages: aiCalendarPages{d.Entities}, Marks: marks, Tiers: d.Campaigns},
			calendarai.EventKind{Svc: d.Calendar, Tiers: d.Campaigns, Pages: aiCalendarPages{d.Entities}, Rolls: d.Rolls, Tables: d.Tables},
			calendarai.WeatherKind{Svc: d.Calendar},
		}
	})
	// Where the party is: the calendar's weather by place.
	addAIKinds(15, func(d *aiDeps) []records.Kind {
		if d.Places == nil {
			return nil
		}
		return []records.Kind{calendarai.PartyPlaceKind{Cal: d.Calendar, Places: d.Places, Pages: aiCalendarPages{d.Entities}}}
	})
	addAIKinds(40, func(d *aiDeps) []records.Kind {
		if d.Rolls == nil {
			return nil
		}
		return []records.Kind{calendarai.RollNightKind{Cal: d.Calendar, Rolls: d.Rolls}}
	})
	// Moons set by hand: the calendar service's moon mark half.
	addAIKinds(50, func(d *aiDeps) []records.Kind {
		ms, _ := d.Calendar.(calendar.MoonMarkService)
		rv, _ := d.Calendar.(calendar.MoonRevealService)
		if ms == nil && rv == nil {
			return nil
		}
		return []records.Kind{calendarai.MoonKind{Cal: d.Calendar, Marks: ms, Reveals: rv}}
	})
	addAIKinds(60, func(d *aiDeps) []records.Kind {
		if !d.Health.IsHealthy(rolltables.PluginSlug) {
			return nil
		}
		return []records.Kind{d.Tables}
	})
	addAIKinds(70, func(d *aiDeps) []records.Kind {
		pay, _ := d.Carried.(records.ShopPayAPI)
		kinds := []records.Kind{
			records.ShopStockKind(d.Entities, d.Relations, pay),
			records.CarriedItemKind(d.Entities, d.Relations, d.Carried),
			records.PageLinkKind{Entities: d.Entities, Rels: d.Relations, Views: d.Entities},
			records.PinKind{Svc: aiMapsAdapter{d.Maps}, Entities: d.Entities},
			records.MapSketchKind{Svc: aiMapSketchAdapter{maps: d.Maps, drawings: d.Drawings}, Pins: aiMapsAdapter{d.Maps}},
			records.HexMapKind{Svc: aiHexMapAdapter{maps: d.Maps, hexes: d.Hexes}, Maps: aiMapsAdapter{d.Maps}},
			records.MapRoadKind{Svc: aiRoadAdapter{drawings: d.Drawings}, Maps: aiMapsAdapter{d.Maps}},
			records.NoteKind{Svc: d.Notes, Entities: d.Entities, Access: d.NoteAccess, Nights: noteNights(d.Notes)},
		}
		if d.PlayerNotes != nil {
			kinds = append(kinds, records.PlayerNoteKind{Svc: d.PlayerNotes, Entities: d.Entities})
		}
		kinds = append(kinds, *d.HouseRules, records.SystemEntryKind{Svc: d.SystemEntries})
		if d.ChoiceRules != nil {
			kinds = append(kinds, records.HeroChoiceRuleKind{Svc: d.ChoiceRules})
		}
		return kinds
	})
	addAIKinds(140, func(d *aiDeps) []records.Kind {
		if d.Homebrew == nil {
			return nil
		}
		return []records.Kind{
			records.FieldRuleKind{Svc: d.Homebrew},
			records.LocalWordKind{Svc: d.Homebrew, Entities: d.Entities},
		}
	})
	// A category field of type rule needs the rules; without them the kind
	// still adds every other kind of field.
	addAIKinds(160, func(d *aiDeps) []records.Kind {
		return []records.Kind{records.CategoryFieldKind{Types: d.Entities, Rules: d.Homebrew}}
	})
	addAIKinds(170, func(d *aiDeps) []records.Kind {
		if d.Encounters == nil {
			return nil
		}
		return []records.Kind{records.EncounterKind{Svc: aiEncountersAdapter{svc: d.Encounters}, Entities: d.Entities, Tests: d.Tests, Monsters: d.Monsters}}
	})
	addAIKinds(180, func(d *aiDeps) []records.Kind {
		return []records.Kind{
			records.FolderKind{Svc: aiFoldersAdapter{folders: d.Folders, types: d.Entities}},
			d.Nights,
			records.TagKind{Svc: d.Tags, Pages: d.Entities},
		}
	})
	addAIKinds(200, func(d *aiDeps) []records.Kind {
		if d.ItemLooks == nil {
			return nil
		}
		return []records.Kind{records.ItemLookKind{Svc: d.ItemLooks, Entities: d.Entities, Owners: aiMenuAdapter{campaigns: d.Campaigns, types: d.Entities}}}
	})
	// A token is drawn by the reviewer's browser and written through the
	// entity service's own token checks.
	addAIKinds(205, func(d *aiDeps) []records.Kind {
		return []records.Kind{records.TokenKind{Pages: d.Entities, Pictures: d.TokenPictures}}
	})
	addAIKinds(210, func(d *aiDeps) []records.Kind {
		if d.PageMaps == nil {
			return nil
		}
		return []records.Kind{records.PageMapKind{Svc: d.PageMaps, Entities: d.Entities}}
	})
	addAIKinds(220, func(d *aiDeps) []records.Kind {
		return []records.Kind{calendarai.GeneratorKind{Cal: d.Calendar, Tables: d.Tables, Weather: d.Calendar, Rolls: d.Rolls, Structure: d.Calendar, Eras: d.Calendar, Places: d.Places, Reveals: revealsOf(d.Calendar)}}
	})
}

// aiAddonChecker is the add-on switch AI Import's feature gate reads.
type aiAddonChecker interface {
	IsEnabledForCampaign(ctx context.Context, campaignID, addonSlug string) (bool, error)
}

// noteNights is the game night entry lookup for note blocks, none without
// the notes widget.
func noteNights(svc notes.NoteService) records.NoteNightsAPI {
	if svc == nil {
		return nil
	}
	return aiNoteNightsAdapter{notes: svc}
}

// aiFeatureGate names, by kind, the features a campaign has switched off,
// using the same add-ons their pages are gated on: the calendar and what is
// written onto it, game nights (which need the calendar too), maps, Player
// Notes, Crafting, card decks and cut scenes. A failed check counts the feature
// as on, so a lookup error never blocks an import; the feature's own routes
// still gate it.
func aiFeatureGate(addons aiAddonChecker) func(ctx context.Context, campaignID string) records.OffFeatures {
	return func(ctx context.Context, campaignID string) records.OffFeatures {
		off := func(slug string) bool {
			on, err := addons.IsEnabledForCampaign(ctx, campaignID, slug)
			return err == nil && !on
		}
		out := records.OffFeatures{}
		if off(calendar.PluginSlug) {
			for _, k := range []string{calendarai.KindCalendar, "event", "weather", calendarai.KindPartyPlace, "roll-night", "moon", "game-night"} {
				out[k] = "Calendar"
			}
		}
		if off(sessions.SessionsAddonSlug) {
			out["game-night"] = "Game nights"
		}
		if off(transformations.AddonSlug) {
			out["layer"] = "Transformations"
		}
		if off(decks.AddonSlug) {
			out["deck"], out["card"] = "Card decks", "Card decks"
		}
		if off(cutscenes.AddonSlug) {
			out[cutscenes.KindName] = "Cut scenes"
		}
		if off(mysteries.AddonSlug) {
			out[mysteries.AIKind] = "Mysteries"
		}
		if off(herothreads.AddonSlug) {
			out[herothreads.AIKind] = "Hero threads"
		}
		if off(worldturn.AddonSlug) {
			out[worldturn.AIKind] = "World turn"
		}
		if off("maps") {
			out["map"], out["hex-map"], out["road"], out["pin"] = "Maps", "Maps", "Maps", "Maps"
		}
		if off(entity_notes.AddonSlug) {
			out[records.KindPlayerNote] = "Player Notes"
		}
		if off(crafting.AddonSlug) {
			for _, k := range []string{"recipe", "material", "drops", "bench"} {
				out[k] = "Crafting"
			}
		}
		if off(armory.AddonSlug) {
			for _, k := range []string{"shop-room", "storefront", "item-look"} {
				out[k] = "Armory"
			}
		}
		return out
	}
}

// revealsOf is the calendar service's moon reveal half, or nil when this
// build's calendar service has none.
func revealsOf(c any) calendar.MoonRevealService {
	rv, _ := c.(calendar.MoonRevealService)
	return rv
}
