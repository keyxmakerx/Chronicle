package history

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A save point holds every row a campaign owns, and going back puts those
// rows back. Which tables those are is read from the live schema each time,
// not listed by hand, so a table a later change adds is saved without anyone
// remembering to add it here. Only the exceptions are listed.

// notSaved are campaign tables a save point leaves alone, so going back never
// changes them. Each group says why.
var notSaved = map[string]bool{
	// Records of what happened. History is never rewound, or going back would
	// erase the record of what it undid.
	"audit_log": true, "sync_changes": true, "sync_change_watermarks": true,
	"sync_events": true, "sync_attention": true, "sync_calendar_date_beacons": true,
	"sheet_field_changes": true, "sheet_history_access": true, "entity_versions": true,
	"note_versions": true, "api_request_log": true, "api_security_events": true,
	"ai_connection_calls": true, "ai_connection_alerts": true, "ai_brought_pictures": true, "notifications": true,
	"player_changes": true, "player_change_kept_pages": true, "player_change_packs": true,
	"campaign_rolls": true, "fight_records": true,
	"campaign_save_points": true, "campaign_save_point_parts": true,
	"campaign_rewinds": true, "campaign_history_access": true, "campaign_save_point_occasions": true,

	// Who may get in, and the keys they use. Going back must never give back
	// access the Director took away.
	"campaign_members": true, "campaign_invites": true, "campaign_guest_codes": true,
	"campaign_entry_grants": true, "ownership_transfers": true, "api_keys": true,
	"foundry_vtt_campaign_tokens": true, "ai_connections": true,
	"ai_connection_requests": true, "ai_campaign_access": true, "ai_note_access": true,
	"notes_app_grants": true, "campaign_storage_limits": true,
	"session_calendar_feed_tokens": true, "session_calendar_feed_settings": true,
	// Who may see or use one thing: a page, a tag, a group, a stash, a deck,
	// a tracker, a shared design.
	"entity_permissions": true, "tag_permissions": true, "campaign_group_members": true,
	"stash_viewers": true, "design_share_owners": true, "deck_players": true,
	"tracker_players": true,

	// The link between Chronicle and Foundry. It names things on both sides;
	// after going back Foundry reloads from Chronicle through it.
	"sync_mappings": true, "foundry_players": true, "foundry_scenes": true,
	"foundry_scene_reports": true, "foundry_monster_lists": true,
	"foundry_monster_matches": true,

	// Real-world plans: when the group meets and who can come. The story goes
	// back; next Tuesday's game night does not.
	"sessions": true, "slot_proposals": true, "member_availability": true,
	"member_availability_status": true, "availability_exceptions": true,
	"session_event_dismissals": true,
	// What members jotted down during a game night belongs to that night.
	"session_night_lines": true,

	// The heroes' tokens for tonight's session, which is played in real time.
	// Going back to before they were kept would refill them unannounced.
	"encounter_party_pools": true,

	// One person's own settings and in-progress work.
	"dm_screen_prefs": true, "entity_favorites": true, "saved_filters": true,
	"campaign_member_look_picks": true, "customize_drafts": true,
	"deck_fresh_seen": true, "campaign_roll_member_dice": true,
	"hero_levelup_lease": true, "player_change_seen": true,

	// Which features the campaign has turned on. Turning one off by going back
	// would hide its pages without anyone choosing that.
	"campaign_addons": true, "campaign_extensions": true,
	"campaign_package_updates": true,

	// Pictures stay as they are: their files live on disk, outside any copy.
	"media_files": true,
}

// keptAsIs are neither copied nor put back: what people write for
// themselves. A save point holds no one's own notes, and going back cannot
// erase them.
var keptAsIs = map[string]bool{
	"notes": true, "note_attachments": true, "note_pictures": true,
	"entity_notes": true, "armory_hero_notes": true,
}

// keptColumns are columns going back does not simply replace on a row that
// exists both now and in the save point: who may see the row, and what
// players wrote on it. mergeRow keeps the stricter audience of the two, so
// going back never returns a secret the Director has since hidden again, and
// keeps today's owners, share links and players' notes. A row deleted since
// comes back as it was; a row made since goes.
var keptColumns = map[string]bool{
	"visibility": true, "visibility_rules": true, "visibility_override": true,
	"prior_visibility": true, "is_private": true, "dm_only": true, "hidden": true,
	"is_visible": true, "shared": true, "owner_user_id": true,
	"is_hidden": true, "hidden_from_players": true, "hidden_until_begins": true,
	"players_see": true, "shown": true, "new_pages_hidden": true, "gm_only": true,
	"link_on": true, "link_token": true, "who": true, "announced": true,
	"fog_enabled": true, "fog_exploration": true, "explored": true, "is_explored": true,
	"player_notes": true, "player_notes_html": true,
}

// audienceName matches a column that, by its name, may decide who sees a row.
// notAudience are the ones that match and do not. A saved column that matches
// must be in one of the two lists, so a new way of hiding something is never
// undone by going back because nobody thought of it here.
var audienceName = regexp.MustCompile(`visib|audience|hidden|private|dm_only|gm_only|director_only|shown|shared|reveal|explor|fog|announce|^who$|players_`)

var notAudience = map[string]bool{
	"armory_item_shares.shared_by": true, "cutscene_showings.shown_by": true,
	"cutscene_showings.shown_at": true, "encounter_shown.shown_by": true,
	"encounter_shown.shown_at": true, "campaign_roll_settings.players_pick": true,
	// What a new event of the kind starts with, not whether one is shown.
	"calendar_event_kinds.default_announced": true,
	// When a page was first shown, for ordering.
	"entities.revealed_at": true,
}

// keptSettings are the campaign settings going back leaves as they are now:
// who is a co-DM, who was removed, the owner's handover choice, what new pages
// start as, and the game system (like add-ons, a feature turned on).
var keptSettings = []string{
	"dm_grant_ids", "removed_member_ids", "handover_after_months",
	"default_visibility", "system_id",
}

// campaignRowColumns are the columns of the campaign's own row that going back
// puts back: its words and its look. Its address, access and owner stay.
var campaignRowColumns = []string{
	"name", "description", "settings", "backdrop_path", "sidebar_config",
	"dashboard_layout", "owner_dashboard_layout",
}

// column is one column of the live schema.
type column struct {
	Name      string
	Nullable  bool
	Generated bool
}

// foreignKey is one column that points at another table's column.
type foreignKey struct {
	Table, Column, RefTable, RefColumn string
	// OnDelete is the key's delete rule: CASCADE, SET NULL, RESTRICT or NO
	// ACTION.
	OnDelete string
}

// schemaInfo is what the plan is built from, read from information_schema.
type schemaInfo struct {
	Columns map[string][]column
	Keys    []foreignKey
	// PK is each table's primary key columns, in order.
	PK map[string][]string
}

// tablePlan is how one table's rows are found for a campaign. Where is a SQL
// condition on alias t; it takes Args copies of the campaign id.
type tablePlan struct {
	Name    string
	Columns []string
	Where   string
	Args    int
	// Kept tables are planned but neither copied nor put back.
	Kept bool
	// Depth is how many tables away from a campaign_id column the rows are
	// found: 0 for a table with its own. Children are emptied before parents.
	Depth int
}

// savePlan is every table a save point holds, parents before children.
type savePlan struct {
	Tables []tablePlan
}

// buildPlan reads which tables belong to a campaign: every table with a
// campaign_id column, then every table whose rows hang off one of those by a
// foreign key, to any depth. A table hanging off a table that is not saved
// (a game night's own rows) is not saved either, so a row is never put back
// whose parent stayed behind.
func buildPlan(s schemaInfo) savePlan {
	type found struct {
		plan    tablePlan
		builder func(alias string, depth int) (string, int)
	}
	scope := map[string]*found{}
	hasCol := func(table, name string) bool {
		for _, c := range s.Columns[table] {
			if c.Name == name {
				return true
			}
		}
		return false
	}
	notNull := func(table, name string) bool {
		for _, c := range s.Columns[table] {
			if c.Name == name {
				return !c.Nullable
			}
		}
		return false
	}
	campaignTable := map[string]bool{}
	for table := range s.Columns {
		if hasCol(table, "campaign_id") {
			campaignTable[table] = true
		}
	}

	names := make([]string, 0, len(s.Columns))
	for table := range s.Columns {
		names = append(names, table)
	}
	sort.Strings(names)

	for _, table := range names {
		if table == "campaigns" || notSaved[table] || !campaignTable[table] {
			continue
		}
		scope[table] = &found{
			plan: tablePlan{Name: table, Where: "t.campaign_id = ?", Args: 1, Kept: keptAsIs[table]},
			builder: func(alias string, _ int) (string, int) {
				return alias + ".campaign_id = ?", 1
			},
		}
	}

	// A table with no campaign_id of its own is found through its parents.
	// Repeat until nothing new is found; each pass reaches one table deeper.
	for depth := 1; depth < 8; depth++ {
		added := false
		for _, table := range names {
			if table == "campaigns" || scope[table] != nil || notSaved[table] || campaignTable[table] {
				continue
			}
			var via []foreignKey
			blocked := false
			for _, k := range s.Keys {
				if k.Table != table || k.RefTable == table {
					continue
				}
				if p := scope[k.RefTable]; p != nil && p.plan.Depth < depth {
					via = append(via, k)
					continue
				}
				// Its parent row is one going back leaves alone: a game night,
				// a member. Putting this row back could leave it pointing at
				// nothing.
				if notNull(table, k.Column) && (notSaved[k.RefTable] || (campaignTable[k.RefTable] && scope[k.RefTable] == nil)) {
					blocked = true
				}
			}
			if blocked || len(via) == 0 {
				continue
			}
			sort.Slice(via, func(i, j int) bool { return via[i].Column < via[j].Column })
			kept := keptAsIs[table]
			for _, k := range via {
				if notNull(table, k.Column) && scope[k.RefTable].plan.Kept {
					kept = true
				}
			}
			links := via
			b := func(alias string, d int) (string, int) {
				parts := make([]string, 0, len(links))
				args := 0
				for _, k := range links {
					inner := fmt.Sprintf("p%d", d)
					cond, n := scope[k.RefTable].builder(inner, d+1)
					parts = append(parts, fmt.Sprintf("%s.`%s` IN (SELECT %s.`%s` FROM `%s` %s WHERE %s)",
						alias, k.Column, inner, k.RefColumn, k.RefTable, inner, cond))
					args += n
				}
				if len(parts) == 1 {
					return parts[0], args
				}
				return "(" + strings.Join(parts, " OR ") + ")", args
			}
			where, args := b("t", 0)
			scope[table] = &found{
				plan:    tablePlan{Name: table, Where: where, Args: args, Kept: kept, Depth: depth},
				builder: b,
			}
			added = true
		}
		if !added {
			break
		}
	}

	out := savePlan{}
	for _, table := range names {
		f := scope[table]
		if f == nil {
			continue
		}
		for _, c := range s.Columns[table] {
			if !c.Generated {
				f.plan.Columns = append(f.plan.Columns, c.Name)
			}
		}
		out.Tables = append(out.Tables, f.plan)
	}
	sort.SliceStable(out.Tables, func(i, j int) bool { return out.Tables[i].Depth < out.Tables[j].Depth })
	return out
}

// PlanProblems checks the save plan against the live schema: every name in
// the exception lists must still be a table, and every table with a
// campaign_id must be either saved or listed as left alone. A rename that
// slipped past the lists shows up here, in a test, instead of as a table
// quietly missing from everyone's save points.
func PlanProblems(ctx context.Context, db *sql.DB) ([]string, error) {
	info, err := readSchema(ctx, db)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, list := range []map[string]bool{notSaved, keptAsIs} {
		for name := range list {
			if _, ok := info.Columns[name]; !ok {
				out = append(out, "listed but not a table: "+name)
			}
		}
	}
	plan := buildPlan(info)
	for _, t := range plan.Tables {
		for _, c := range t.Columns {
			if !t.Kept && audienceName.MatchString(c) && !keptColumns[c] && !notAudience[t.Name+"."+c] {
				out = append(out, "column may decide who sees a row but is not listed: "+t.Name+"."+c)
			}
		}
	}
	for table, cols := range audienceDocs {
		for _, name := range cols {
			if !slices.ContainsFunc(info.Columns[table], func(c column) bool { return c.Name == name }) {
				out = append(out, "listed but not a column: "+table+"."+name)
			}
		}
	}
	inPlan := map[string]bool{}
	for _, t := range plan.Tables {
		inPlan[t.Name] = true
	}
	for table, cols := range info.Columns {
		for _, c := range cols {
			if c.Name == "campaign_id" && table != "campaigns" && !inPlan[table] && !notSaved[table] {
				out = append(out, "campaign table neither saved nor left alone: "+table)
			}
		}
	}
	for _, name := range campaignRowColumns {
		found := false
		for _, c := range info.Columns["campaigns"] {
			found = found || c.Name == name
		}
		if !found {
			out = append(out, "campaigns has no column "+name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// PlanTables lists the tables a save point holds and the campaign tables it
// leaves as they are because people wrote them for themselves (keptAsIs).
func PlanTables(ctx context.Context, db *sql.DB) (saved, kept []string, err error) {
	info, err := readSchema(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range buildPlan(info).Tables {
		if t.Kept {
			kept = append(kept, t.Name)
		} else {
			saved = append(saved, t.Name)
		}
	}
	sort.Strings(saved)
	sort.Strings(kept)
	return saved, kept, nil
}
