package records

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// pageArt is what art a page has, as the Actor may see it: whether there is
// a picture, a cover, a token (and whether it moves) and a framed portrait.
// It never carries a file's id or path; an AI can't open those, and a path is
// not its to know. TakesToken says whether the page's sheet has a token at
// all, so a place or a lore page is never listed as missing one.
type pageArt struct {
	Picture, Cover    bool
	TakesToken, Token bool
	Moving, Portrait  bool
}

// artOf reads a page's art through the same field restriction every other
// reader uses, so a GM-only token reads as absent to a player's AI.
func artOf(e *entities.Entity, types []entities.EntityType, kept entities.KeptParts, canSeeGM bool, userID string, isOwner bool) pageArt {
	shown := *e
	kept.Withhold(userID, &shown)
	art := pageArt{Picture: filled(shown.ImagePath), Cover: filled(shown.CoverImagePath)}
	var typeDefs []entities.FieldDefinition
	for _, t := range types {
		if t.ID == e.EntityTypeID {
			typeDefs = t.Fields
			break
		}
	}
	for _, d := range entities.MergeFields(typeDefs, e.FieldOverrides) {
		if d.Key == entities.TokenFieldKey {
			art.TakesToken = true
			break
		}
	}
	if !art.TakesToken {
		return art
	}
	rules := kept.FieldRules(e, typeDefs, userID)
	// Probe with a stand-in value so a token hidden from this reader reads the
	// same whether or not one is stored: say nothing about it either way.
	probe := entities.FilterRestrictedFields(map[string]any{entities.TokenFieldKey: "x"}, rules, canSeeGM, isOwner)
	if _, seen := probe[entities.TokenFieldKey]; !seen {
		art.TakesToken = false
		return art
	}
	vals := entities.FilterRestrictedFields(e.FieldsData, rules, canSeeGM, isOwner)
	art.Token = filledAny(vals[entities.TokenFieldKey])
	art.Moving = art.Token && filledAny(vals[entities.TokenLoopFieldKey]) && vals[entities.TokenMotionFieldKey] == entities.TokenMotionMoving
	art.Portrait = filledAny(vals[entities.FramedImageFieldKey])
	return art
}

// visibleFieldsOf is a page's field values without the ones hidden from this
// reader.
func visibleFieldsOf(e *entities.Entity, types []entities.EntityType, kept entities.KeptParts, canSeeGM bool, userID string, isOwner bool) map[string]any {
	var typeDefs []entities.FieldDefinition
	for _, t := range types {
		if t.ID == e.EntityTypeID {
			typeDefs = t.Fields
			break
		}
	}
	return entities.FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, typeDefs, userID), canSeeGM, isOwner)
}

func filled(p *string) bool { return p != nil && strings.TrimSpace(*p) != "" }

func filledAny(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

// text is the art lines read_page adds under a page.
func (a pageArt) text() string {
	yn := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	s := "\n\nPicture: " + yn(a.Picture) + "\nCover: " + yn(a.Cover)
	if a.TakesToken {
		token := "no"
		switch {
		case a.Moving:
			token = "yes, moving"
		case a.Token:
			token = "yes, still"
		}
		s += "\nToken: " + token + "\nFramed portrait: " + yn(a.Portrait)
	}
	return s
}

// has is the short list a missing-art page line ends with.
func (a pageArt) has() string {
	var parts []string
	if a.Picture {
		parts = append(parts, "picture")
	}
	if a.Moving {
		parts = append(parts, "moving token")
	} else if a.Token {
		parts = append(parts, "token")
	}
	if a.Portrait {
		parts = append(parts, "framed portrait")
	}
	if len(parts) == 0 {
		return "no art"
	}
	return "has " + strings.Join(parts, ", ")
}

// Art filters for list_pages' `missing`.
const (
	missingPicture  = "picture"
	missingToken    = "token"
	missingPortrait = "portrait"
	missingAny      = "art"
)

// normMissing reads a `missing` value, taking the plain words an AI is
// likely to write.
func normMissing(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", true
	case "picture", "pictures", "image", "images", "art picture":
		return missingPicture, true
	case "token", "tokens":
		return missingToken, true
	case "portrait", "portraits", "framed portrait", "framed":
		return missingPortrait, true
	case "art", "any", "anything", "all":
		return missingAny, true
	}
	return "", false
}

// lacks says whether a page matches a `missing` filter. Token and portrait
// filters only ever match pages whose sheet takes a token; `art` matches a
// page with no picture, or one that takes a token and has none.
func (a pageArt) lacks(missing string) bool {
	switch missing {
	case missingPicture:
		return !a.Picture
	case missingToken:
		return a.TakesToken && !a.Token
	case missingPortrait:
		return a.TakesToken && !a.Portrait
	case missingAny:
		return !a.Picture || (a.TakesToken && !a.Token)
	}
	return true
}

// Which picture of a page view_picture shows.
const (
	PictureMain     = "picture"
	PictureCover    = "cover"
	PictureToken    = "token"
	PicturePortrait = "portrait"
)

// PictureRef is a page's picture as view_picture shows it: the media id to
// read (never a path), which picture it is, and the page's name.
type PictureRef struct {
	MediaID, Which, Page string
}

// PictureOf finds the picture an AI asked to look at, on a page the Actor
// can see, through the same field restriction read_page uses, so a hidden
// page or a GM-only token reads the same as one that does not exist. An
// empty which takes the framed portrait, then the picture, then the token.
func (l *Lookups) PictureOf(ctx context.Context, campaignID string, a Actor, pageName, which string) (PictureRef, error) {
	if l == nil || l.Pages == nil {
		return PictureRef{}, badRequestf("pages can't be looked up on this server")
	}
	run := &lookupRun{l: l, ctx: ctx, campaignID: campaignID, a: a}
	e, err := run.findPage(pageName)
	if err != nil {
		return PictureRef{}, err
	}
	types, err := l.Pages.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return PictureRef{}, err
	}
	isOwner := e.OwnerUserID != nil && *e.OwnerUserID == a.UserID
	kept := run.kept(e)
	art := artOf(e, types, kept, run.director(), a.UserID, isOwner)
	shown := *e
	kept.Withhold(a.UserID, &shown)
	ids := map[string]string{
		PictureMain:  mediaIDOf(shown.ImagePath),
		PictureCover: mediaIDOf(shown.CoverImagePath),
	}
	if art.TakesToken {
		// Read each id from the fields this reader may see: a framed portrait
		// can be hidden on its own even when the token is not.
		vals := visibleFieldsOf(e, types, kept, run.director(), a.UserID, isOwner)
		ids[PictureToken], _ = vals[entities.TokenFieldKey].(string)
		ids[PicturePortrait], _ = vals[entities.FramedImageFieldKey].(string)
	}
	w := strings.ToLower(strings.TrimSpace(which))
	switch w {
	case "":
		for _, k := range []string{PicturePortrait, PictureMain, PictureToken} {
			if strings.TrimSpace(ids[k]) != "" {
				w = k
				break
			}
		}
		if w == "" {
			return PictureRef{}, badRequestf("%s has no picture, token or framed portrait", quote(e.Name))
		}
	case "image", "main", "page picture":
		w = PictureMain
	case "tokens", "still token":
		w = PictureToken
	case "framed", "framed portrait", "hover":
		w = PicturePortrait
	case "banner":
		w = PictureCover
	}
	id, known := ids[w]
	if !known && w != PictureToken && w != PicturePortrait {
		return PictureRef{}, badRequestf("which takes picture, cover, token or portrait, not %s", quote(which))
	}
	if strings.TrimSpace(id) == "" {
		return PictureRef{}, badRequestf("%s has no %s", quote(e.Name), w)
	}
	return PictureRef{MediaID: strings.TrimSpace(id), Which: w, Page: e.Name}, nil
}

// mediaIDOf takes a page picture's stored value, which may be a bare media
// id or an older "2026/03/<id>.jpg" path, down to the id.
func mediaIDOf(p *string) string {
	if !filled(p) {
		return ""
	}
	s := strings.TrimSpace(*p)
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, "."); i > 0 {
		s = s[:i]
	}
	return s
}

// picture answers `what: picture` in words: the connector's view_picture
// shows the image itself, and a pasted answer can carry no image, so this
// says which picture there is under the same sight rules.
func (run *lookupRun) picture(name, which string) (LookupAnswer, error) {
	ref, err := run.l.PictureOf(run.ctx, run.campaignID, run.a, name, which)
	if err != nil {
		return LookupAnswer{Chip: "Picture · " + name}, err
	}
	return LookupAnswer{
		Chip: "Picture · " + ref.Page,
		Text: fmt.Sprintf("%s has a %s. Only a connected AI app can be shown it (view_picture); a pasted answer carries no image.", ref.Page, ref.Which),
	}, nil
}
