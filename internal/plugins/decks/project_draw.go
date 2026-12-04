package decks

import (
	"bytes"
	"context"
)

// ProjectDrawHTML renders ProjectDraw for a card of a Director's deck, so a
// plugin that draws for its own purpose (crafting) can show the card the way
// every deck screen does without importing this package's templates.
func ProjectDrawHTML(ctx context.Context, l Look, c DirectorCard) (string, error) {
	f := dirFace(c)
	f.Picture = ""
	var b bytes.Buffer
	if err := ProjectDraw(l, f).Render(ctx, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}
