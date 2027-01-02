package sessions

// Two people writing one recap must not overwrite each other. A reader who can
// write is told which version they loaded and sends it back with the save; the
// version is compared under the game night's lock, so nothing can slip between
// the check and the write. A save that sends none overwrites, as before.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strings"
)

// recapRev is a stored recap's version: opaque to clients, equal exactly when
// the stored text is. It is a number because the page editor keeps only
// numbers, and 48 bits so that it survives JavaScript.
func recapRev(recap, recapHTML *string) int64 {
	sum := sha256.Sum256([]byte(strPtrVal(recap) + "\x00" + strPtrVal(recapHTML)))
	var b [8]byte
	copy(b[2:], sum[:6])
	return int64(binary.BigEndian.Uint64(b[:]))
}

// RecapSaved is what a recap save did.
type RecapSaved struct {
	// Rev is the version now stored.
	Rev int64
	// Clash is the newer stored text when the save was refused because
	// someone else wrote since the caller loaded; nothing was written.
	Clash *DatedRecap
}

// recapClashes reports whether a save based on base must not replace current.
// Saving what is already there is never a clash, so a retry is harmless.
func recapClashes(base *int64, current, next int64) bool {
	return base != nil && *base != current && next != current
}

// SaveRecap saves the recap of one night like UpdateNightRecap, but refuses
// with a Clash when base is given and is no longer the stored version.
func (s *sessionService) SaveRecap(ctx context.Context, id, date string, recap, recapHTML *string, base *int64) (RecapSaved, error) {
	recap, recapHTML = cleanRecap(recap, recapHTML)
	if date == "" && base == nil {
		return RecapSaved{Rev: recapRev(recap, recapHTML)}, s.repo.UpdateRecap(ctx, id, recap, recapHTML)
	}
	var out RecapSaved
	err := saveNight(func() (NightTarget, error) {
		if date == "" {
			return NightTarget{}, nil
		}
		session, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return NightTarget{}, err
		}
		if _, err := s.ResolveNight(ctx, session, date); err != nil {
			return NightTarget{}, err
		}
		return targetOf(session, date), nil
	}, func(night NightTarget) error {
		var err error
		out, err = s.repo.SaveNightRecap(ctx, id, night, recap, recapHTML, base)
		return err
	})
	return out, err
}

// clashDoc is a newer recap as an editor document. One typed in the plain box
// has no document, and the editor's "keep both" needs one or it drops theirs,
// so it is built from the served HTML's lines.
func clashDoc(servedHTML string) string {
	text := strings.NewReplacer("</p>", "\n", "<br>", "\n", "<br/>", "\n", "</li>", "\n").Replace(servedHTML)
	var paragraphs []map[string]any
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(linePlainText(line)); line != "" {
			paragraphs = append(paragraphs, map[string]any{"type": "paragraph",
				"content": []any{map[string]any{"type": "text", "text": line}}})
		}
	}
	if paragraphs == nil {
		return ""
	}
	doc, err := json.Marshal(map[string]any{"type": "doc", "content": paragraphs})
	if err != nil {
		return ""
	}
	return string(doc)
}
