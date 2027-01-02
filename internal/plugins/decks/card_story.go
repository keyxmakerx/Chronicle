package decks

// card_story.go is "Where it has been": what the deck's log says of one card,
// in short lines. A Director reads every line of the card. A player reads the
// lines of this one copy since it last left the pile, and of those only what
// they could have seen: their own hero's lines, and the moments the card was
// laid, shown or played in front of everyone. So the lines can never say that
// someone else had been holding a card in secret.

import (
	"strings"
	"time"
)

// storyMax is how many lines an opened card tells, the newest ones.
const storyMax = 8

// StoryLine is one thing that happened to a card.
type StoryLine struct {
	At   time.Time
	Text string
}

// storyWords are the log actions worth telling. The hero's name goes in place
// of {hero}; the second form is for a line with no hero to name.
var storyWords = map[string][2]string{
	ActDraw:     {"{hero} drew it", "Drawn from the deck"},
	ActDeal:     {"Dealt to {hero}", "Shown to everyone"},
	ActShow:     {"Shown to everyone", "Shown to everyone"},
	ActPlay:     {"{hero} played it", "Played"},
	ActApprove:  {"{hero} played it", "Played"},
	ActSlip:     {"Slipped to {hero}", "Slipped to another hero"},
	ActDiscard:  {"{hero} threw it away", "Thrown away"},
	ActTakeOff:  {"Taken from in front of {hero}", "Put away"},
	ActTakeBack: {"Taken back from {hero}", "Taken back"},
}

// openToAll says a line is of something the whole table saw.
func openToAll(l LogLine) bool {
	switch l.Action {
	case ActShow, ActPlay, ActApprove, ActTakeOff:
		return true
	case ActDeal:
		return l.HolderEntityID == ""
	}
	return false
}

func (r *request) story(d Deck, c Copy) ([]StoryLine, error) {
	log, err := r.s.repo.ListLog(r.ctx, r.cid, d.ID, LogKept)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	names := map[string]string{}
	heroName := func(id string) (string, error) {
		if id == "" {
			return "", nil
		}
		if n, ok := names[id]; ok {
			return n, nil
		}
		h, ok, err := r.s.heroes.InCampaign(r.ctx, r.cid, id)
		if err != nil {
			return "", apperrorInternal(err)
		}
		if ok && !r.v.Director {
			if ok, err = r.s.heroes.Viewable(r.ctx, r.cid, id, r.v); err != nil {
				return "", apperrorInternal(err)
			}
		}
		if ok {
			names[id] = h.Name
		} else {
			names[id] = ""
		}
		return names[id], nil
	}
	var out []StoryLine
	for _, l := range log {
		w, told := storyWords[l.Action]
		if !told || l.CardID != c.CardID {
			continue
		}
		if !r.v.Director {
			if l.CopyID != c.ID {
				continue
			}
			own, err := r.owns(l.HolderEntityID)
			if err != nil {
				return nil, err
			}
			if !own && !openToAll(l) {
				continue
			}
		}
		n, err := heroName(l.HolderEntityID)
		if err != nil {
			return nil, err
		}
		text := w[1]
		if n != "" {
			text = strings.Replace(w[0], "{hero}", n, 1)
		}
		out = append(out, StoryLine{At: l.CreatedAt, Text: text})
		if len(out) == storyMax {
			break
		}
	}
	// The log is read newest first and told oldest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}
