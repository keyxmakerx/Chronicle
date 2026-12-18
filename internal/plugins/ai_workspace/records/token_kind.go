package records

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// TokenPagesAPI is the slice of the entity service the token kind needs:
// finding the page, its category (to know whether it takes a token) and
// writing the token keys, which the service checks like every other writer's.
type TokenPagesAPI interface {
	GetBySlug(ctx context.Context, campaignID, slug string) (*entities.Entity, error)
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
	UpdateImage(ctx context.Context, entityID, imagePath string) error
	CheckImagePath(ctx context.Context, entityID, imagePath string) error
}

// TokenPictureAPI checks a picture a token block names by id.
type TokenPictureAPI interface {
	// TokenPicture says where a usable picture of the campaign came from:
	// "" for one already in the campaign, a site's name for one an AI
	// brought by link, or "drop" for one its app sent. It errs for an id
	// that is no picture of this campaign a page may show.
	TokenPicture(ctx context.Context, campaignID, mediaID string) (source string, err error)
}

// tokenFrames are the token maker's frames by id, with the names its picker
// shows. roundOnlyFrames can't be cut square. test/js/ai_token_frames.test.mjs
// pins both to static/js/token_frames.js.
var (
	tokenFrames = map[string]string{
		"stone": "Carved stone", "granite": "Granite", "marble": "Marble", "obsidian": "Obsidian",
		"snowflake": "Snowflake obsidian", "mahogany": "Mahogany obsidian", "leather": "Adventurer leather",
		"bronze": "Weathered bronze", "rustiron": "Rusted iron", "ink": "Ink on washi", "fire": "Ring of fire",
		"shadow": "Living shadow", "paper": "Paper storybook", "oak": "Coopered oak", "bone": "Bone",
		"briar": "Briar", "gear": "Clockwork", "geode": "Amethyst geode", "jewels": "Jewelled gold",
		"acid": "Acid", "blizzard": "Blizzard", "chain": "Iron chain", "divine": "Divine", "inkring": "Ink ring",
		"lava": "Molten lava", "arcane": "Arcane", "prismatic": "Prismatic", "astral": "Astral", "rope": "Rope",
		"scales": "Dragon scales", "ghost": "Ghost mist", "poison": "Poison gas", "stainedglass": "Stained glass",
		"storm": "Thunderstorm", "watercolor": "Watercolour", "whirlpool": "Whirlpool", "none": "Plain circle",
		"backlight": "Backlight", "compass": "Compass ring", "emberedge": "Ember edge", "enamel": "Enamel band",
		"giltwire": "Twisted gold wire", "ivy": "Ivy", "runethread": "Rune thread", "silverband": "Silver band",
	}
	roundOnlyFrames = map[string]bool{
		"ink": true, "fire": true, "shadow": true, "paper": true, "acid": true, "blizzard": true,
		"divine": true, "inkring": true, "lava": true, "arcane": true, "prismatic": true, "astral": true,
		"ghost": true, "poison": true, "storm": true, "watercolor": true, "whirlpool": true,
		"backlight": true, "emberedge": true, "runethread": true,
	}
	// tokenColours are the token maker's named colours (its COLOURS list).
	tokenColours = map[string]string{
		"red": "#b02a24", "orange": "#e07a1c", "gold": "#d4a62a", "green": "#3c9a4a", "teal": "#2a8f9a",
		"blue": "#2f5fc8", "purple": "#7a3fb8", "pink": "#c8408a", "white": "#ecebe6", "black": "#26262a",
	}
	tokenHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func tokenColourList() string {
	names := make([]string, 0, len(tokenColours))
	for k := range tokenColours {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// tokenColourName is the word for a stored colour, or the colour itself.
func tokenColourName(hex string) string {
	for k, v := range tokenColours {
		if v == hex {
			return k
		}
	}
	return hex
}

// TokenFrameChoices lists the frame ids and the round-only ones, for the test
// that pins them to the token maker.
func TokenFrameChoices() (ids, roundOnly []string) {
	for id := range tokenFrames {
		ids = append(ids, id)
	}
	for id := range roundOnlyFrames {
		roundOnly = append(roundOnly, id)
	}
	sort.Strings(ids)
	sort.Strings(roundOnly)
	return ids, roundOnly
}

// TokenKind gives a creature or NPC page a token made from its own picture,
// in a frame, colour and shape the AI picks from the token maker's lists.
// The token is drawn in the reviewer's browser with the token maker's own
// engine when they apply (Plan.Client carries what to draw), and uploaded as
// a picture of the campaign; Apply then writes it with the look, so the page
// changes only once the drawn token exists. Only the Director and co-DMs ask
// for one: they may change any creature or NPC, as on the Hero stage.
type TokenKind struct {
	Pages TokenPagesAPI
	// Pictures checks a picture named with the picture key; nil leaves the
	// key off, so a token is made only from the page's own picture.
	Pictures TokenPictureAPI
}

func (TokenKind) Name() string  { return "token" }
func (TokenKind) Label() string { return "Token" }
func (TokenKind) Brief() string {
	return "a creature's or NPC's map token, made from the picture its page already has, in a frame and colour you pick"
}
func (TokenKind) Doc() string {
	return "A map token for a creature or NPC page, made from the page's own picture, or from the picture named by `picture` (`list_pages` with `missing: token` lists pages without a token). " +
		"Matched by `page`. It replaces any token the page has, and is saved still; a moving frame moves once the Director remakes it with Make token. Keys: " +
		"`picture` (a picture id from list_pictures or bring_picture; it becomes the page's picture too, replacing any it has; leave it out to use the page's own picture), " +
		"`frame` (" + tokenFrameList() + "), " +
		"`colour` (" + tokenColourList() + ", or any #rrggbb; leave it out for the frame's own colour), " +
		"`shape` (round or square; the frames marked round only are always round).\n\n" +
		"```\n---\nkind: token\npage: Goblin Sneak\nframe: rustiron\ncolour: green\n---\n```"
}

func tokenFrameList() string {
	ids, _ := TokenFrameChoices()
	parts := make([]string, len(ids))
	for i, id := range ids {
		p := id + " (" + tokenFrames[id]
		if roundOnlyFrames[id] {
			p += ", round only"
		}
		parts[i] = p + ")"
	}
	return strings.Join(parts, ", ")
}

// Title names the review row: "Token of Goblin Sneak".
func (TokenKind) Title(r Record) string {
	if p := tokenPage(r); p != "" {
		return "Token of " + p
	}
	return ""
}

func tokenPage(r Record) string {
	if p := r.Str("page"); p != "" {
		return p
	}
	return r.Name
}

// tokenLook is a checked record: the page and what to draw on it.
type tokenLook struct {
	page          *entities.Entity
	frame, colour string
	shape         string
	// picture is the media id the token is drawn from. newPicture is set
	// when it is not the page's picture yet, and source is where it came
	// from, as TokenPicture says.
	picture    string
	newPicture bool
	source     string
}

// tokenClient is what the reviewer's browser draws, as Plan.Client.
type tokenClient struct {
	Token    bool   `json:"token"`
	Campaign string `json:"campaign"`
	Entity   string `json:"entity"`
	Picture  string `json:"picture"`
	Name     string `json:"name"`
	Frame    string `json:"frame"`
	Colour   string `json:"colour"`
	Shape    string `json:"shape"`
}

// TokenClientPicture is the picture a token row's browser plan draws from,
// or "" when client is not a token plan; the review template turns it into
// a link the reviewer's browser may open.
func TokenClientPicture(client string) string {
	var c tokenClient
	if json.Unmarshal([]byte(client), &c) != nil || !c.Token {
		return ""
	}
	return c.Picture
}

// tokenMade is what the browser sends back at apply: the drawn token's media
// id and where the picture sat in it, for the token maker to reopen.
type tokenMade struct {
	Token string         `json:"token"`
	Place map[string]any `json:"place"`
}

func (k TokenKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	l, err := k.read(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: aiplug.PlanError(err)}
	}
	c, _ := json.Marshal(tokenClient{Token: true, Campaign: campaignID, Entity: l.page.ID, Picture: l.picture,
		Name: l.page.Name, Frame: l.frame, Colour: l.colour, Shape: l.shape})
	return Plan{Summary: l.summary(), Client: string(c), Warnings: l.warnings()}
}

func (l tokenLook) summary() string {
	s := fmt.Sprintf("Make a token for %s from its picture: %s frame", l.page.Name, tokenFrames[l.frame])
	if l.newPicture {
		s = fmt.Sprintf("Give %s %s as its picture, and a token from it: %s frame", l.page.Name, l.sourceWords(), tokenFrames[l.frame])
	}
	if l.colour != "" {
		s += ", " + tokenColourName(l.colour)
	}
	if l.shape == "square" {
		s += ", square"
	}
	return s + "."
}

// sourceWords says where a named picture came from, for the review.
func (l tokenLook) sourceWords() string {
	switch l.source {
	case "":
		return "a picture already in the campaign"
	case "drop":
		return "a picture your AI app sent"
	}
	return "a picture from " + l.source
}

func (l tokenLook) warnings() []string {
	var w []string
	if l.newPicture && l.page.ImagePath != nil && strings.TrimSpace(*l.page.ImagePath) != "" {
		w = append(w, "This replaces the picture "+l.page.Name+" has now.")
	}
	if filledAny(l.page.FieldsData[entities.TokenFieldKey]) {
		w = append(w, "This replaces the token "+l.page.Name+" has now.")
	}
	return w
}

// read checks the record against the campaign as it is now.
func (k TokenKind) read(ctx context.Context, campaignID string, a Actor, r Record) (tokenLook, error) {
	var l tokenLook
	if !a.CanAuthorDmOnly() {
		return l, apperror.NewBadRequest("only the Director and co-Directors can give a page a token this way")
	}
	if r.Action == ActionDelete {
		return l, apperror.NewBadRequest("a token can't be removed this way; open the page and use Make token")
	}
	name := tokenPage(r)
	if name == "" {
		return l, apperror.NewBadRequest("page: name the creature or NPC page")
	}
	e, err := k.Pages.GetBySlug(ctx, campaignID, entities.Slugify(name))
	if err != nil || e == nil || e.CampaignID != campaignID || !sameName(e.Name, name) {
		return l, badRequestf("page: no page called %s", quote(name))
	}
	types, err := k.Pages.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return l, err
	}
	var et *entities.EntityType
	for i := range types {
		if types[i].ID == e.EntityTypeID {
			et = &types[i]
			break
		}
	}
	if !entities.TakesToken(et, e) {
		return l, badRequestf("page: %s is not a character or creature page, so it has no token", quote(e.Name))
	}
	l.page = e
	if err := k.readPicture(ctx, campaignID, r, &l); err != nil {
		return l, err
	}
	l.frame = strings.ToLower(strings.TrimSpace(r.Str("frame")))
	if l.frame == "" {
		return l, badRequestf("frame: pick one of %s", tokenFrameList())
	}
	if _, ok := tokenFrames[l.frame]; !ok {
		found := false
		for id, n := range tokenFrames {
			if strings.EqualFold(n, l.frame) {
				l.frame, found = id, true
				break
			}
		}
		if !found {
			return l, badRequestf("frame: %q is not a frame; the frames are %s", r.Str("frame"), tokenFrameList())
		}
	}
	if s := strings.TrimSpace(r.Str("colour")); s != "" && !isNone(s) {
		if tokenHex.MatchString(s) {
			l.colour = strings.ToLower(s)
		} else if hex, ok := tokenColours[strings.ToLower(s)]; ok {
			l.colour = hex
		} else {
			return l, badRequestf("colour: %q is not a colour; write a name (%s) or #rrggbb", s, tokenColourList())
		}
	}
	switch s := strings.ToLower(strings.TrimSpace(r.Str("shape"))); s {
	case "", "round":
		l.shape = "round"
	case "square":
		if roundOnlyFrames[l.frame] {
			return l, badRequestf("shape: the %s frame is round only", tokenFrames[l.frame])
		}
		l.shape = "square"
	default:
		return l, badRequestf("shape: %q is round or square", s)
	}
	return l, nil
}

// readPicture settles which picture the token is drawn from: the one the
// picture key names, else the page's own.
func (k TokenKind) readPicture(ctx context.Context, campaignID string, r Record, l *tokenLook) error {
	own := strings.ToLower(mediaIDOf(l.page.ImagePath))
	named := strings.TrimSpace(r.Str("picture"))
	if named == "" || isNone(named) {
		if own == "" {
			return badRequestf("page: %s has no picture yet; give picture, a picture id from list_pictures or bring_picture, to make one", quote(l.page.Name))
		}
		l.picture = *l.page.ImagePath
		return nil
	}
	if k.Pictures == nil {
		return apperror.NewBadRequest("picture: naming a picture isn't available on this Chronicle site; the token is made from the page's own picture")
	}
	if id, err := uuid.Parse(named); err != nil || id.String() != strings.ToLower(named) {
		return badRequestf("picture: %q is not a picture id; list_pictures and bring_picture give them", named)
	}
	named = strings.ToLower(named)
	src, err := k.Pictures.TokenPicture(ctx, campaignID, named)
	if err != nil {
		return badRequestf("picture: no picture of this campaign has the id %s", named)
	}
	l.picture, l.source, l.newPicture = named, src, named != own
	return nil
}

// Apply writes the token the reviewer's browser drew, with its look. Without
// one (the browser could not draw it) nothing changes.
func (k TokenKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	l, err := k.read(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	var made tokenMade
	if strings.TrimSpace(r.Generated) == "" || json.Unmarshal([]byte(r.Generated), &made) != nil || made.Token == "" {
		return apperror.NewBadRequest("the token could not be drawn in this browser, so nothing changed; open the page and use Make token")
	}
	if id, err := uuid.Parse(made.Token); err != nil || id.String() != made.Token {
		return apperror.NewBadRequest("the drawn token did not upload, so nothing changed")
	}
	framing := map[string]any{"v": 1, "frame": l.frame, "colour": l.colour, "shape": l.shape}
	if len(made.Place) > 0 {
		framing["place"] = made.Place
	}
	norm, err := entities.NormaliseTokenFraming(framing)
	if err != nil {
		return apperror.NewBadRequest("the drawn token's placement could not be read, so nothing changed")
	}
	// The page's picture is set first, so a token never lands on a page
	// whose picture it wasn't drawn from. UpdateImage checks the file is the
	// campaign's own.
	if l.newPicture {
		// Both writes are checked before either is made, so a refused
		// picture never leaves the page half changed.
		if err := k.Pages.CheckImagePath(ctx, l.page.ID, l.picture); err != nil {
			return err
		}
		if err := k.Pages.CheckImagePath(ctx, l.page.ID, made.Token); err != nil {
			return err
		}
		if err := k.Pages.UpdateImage(ctx, l.page.ID, l.picture); err != nil {
			return err
		}
	}
	// MergeFields checks the id names a picture of this campaign, as it does
	// for the token maker's own save.
	return k.Pages.MergeFields(ctx, l.page.ID, map[string]any{
		entities.TokenFieldKey:        made.Token,
		entities.TokenLoopFieldKey:    nil,
		entities.TokenMotionFieldKey:  entities.TokenMotionStill,
		entities.TokenFramingFieldKey: norm,
	})
}

// Export lists nothing: a token is a picture, and its look is read with
// read_page and view_picture.
func (TokenKind) Export(context.Context, string, Actor) (string, error) { return "", nil }
