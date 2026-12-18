package connector

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// LibraryPicture is one of the campaign's own pictures, as list_pictures
// shows it.
type LibraryPicture struct {
	ID, Name string
	Pages    int
}

// PictureLibrary lists the campaign's pictures, newest first, as the media
// library does: no files bound to a note or page, nothing in the Trash.
type PictureLibrary interface {
	ListPictures(ctx context.Context, campaignID string, page, perPage int) ([]LibraryPicture, int, error)
}

// libraryPiece is how many pictures one list_pictures answer holds.
const libraryPiece = 50

// ownerAsker is a connection that reads as the owner and may ask for
// changes: the only kind that brings or lists pictures. toolsFor already
// hides the tools from any other; this is the same rule at the call.
func ownerAsker(sess Session) bool {
	return sess.Conn != nil && sess.Conn.CanAsk && readsAsOwner(sess.Conn)
}

// pictureByID answers view_picture given a picture id. A player's view never
// sees the campaign's library, so only an owner-reading key may look by id.
func (s *Server) pictureByID(ctx context.Context, rpcID json.RawMessage, id string, sess Session, line *CallLine, fail func(string) Outcome) Outcome {
	line.Summary = "Looked at a picture by its id"
	if !readsAsOwner(sess.Conn) {
		return fail("id: only a key that reads as the campaign's owner can look at a picture by its id; give the page's name instead")
	}
	if _, err := uuid.Parse(id); err != nil {
		return fail("id: that is not a picture id; list_pictures and bring_picture give them")
	}
	mime, data, err := s.Pictures.SmallPicture(ctx, sess.Conn.CampaignID, id)
	if err != nil {
		return fail("id: no picture of this campaign has that id")
	}
	line.OK = true
	return imageResult(rpcID, line, mime, data, "The picture "+id+", shown small.")
}

// imageResult is a tool answer holding one picture and a line about it.
func imageResult(rpcID json.RawMessage, line *CallLine, mime string, data []byte, text string) Outcome {
	out := reply(rpcID, map[string]any{
		"content": []map[string]any{
			{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": mime},
			{"type": "text", "text": text},
		},
		"isError": false,
	})
	out.Called = line
	return out
}

// bring answers bring_picture: with a link, the picture is fetched through
// the fence in picture_fetch.go and shown back; without one, a drop link.
func (s *Server) bring(ctx context.Context, id json.RawMessage, sess Session, args map[string]string) Outcome {
	line := &CallLine{Tool: toolBring, Summary: "Tried to bring a picture"}
	fail := func(msg string) Outcome {
		out := toolResult(id, "Not brought: "+strings.TrimRight(msg, ".")+".", true)
		line.Note = msg
		out.Called = line
		return out
	}
	if s.Bringer == nil {
		return fail("bringing pictures isn't available on this Chronicle site")
	}
	if !ownerAsker(sess) {
		return fail("only a key that reads as the campaign's owner and may ask for changes can bring a picture")
	}
	link := strings.TrimSpace(args["link"])
	if link == "" {
		return s.dropLink(id, sess, line, fail)
	}
	pid, host, err := s.Bringer.FromLink(ctx, sess.Conn, link)
	if err != nil {
		return fail(aiplug.PlanError(err))
	}
	line.Summary = "Brought a picture from " + oneLine(host, 80)
	line.OK = true
	text := fmt.Sprintf("Brought the picture from %s as picture id %s. To make it a creature's or NPC's picture and token, send a token block with picture: %s in %s. "+
		"If it is not the picture you meant, just don't use it; it stays in the campaign's library, where the owner can remove it.", host, pid, pid, toolAsk)
	content := []map[string]any{{"type": "text", "text": text}}
	if s.Pictures != nil {
		if mime, data, err := s.Pictures.SmallPicture(ctx, sess.Conn.CampaignID, pid); err == nil {
			content = append([]map[string]any{{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": mime}}, content...)
		}
	}
	out := reply(id, map[string]any{"content": content, "isError": false})
	out.Called = line
	return out
}

// dropLink hands the AI a one-time link to upload a picture file to.
func (s *Server) dropLink(id json.RawMessage, sess Session, line *CallLine, fail func(string) Outcome) Outcome {
	if s.DropBase == "" {
		return fail("this Chronicle site has no public address set, so it can't hand out a drop link; give link instead")
	}
	tok, err := s.Bringer.NewDrop(sess.Conn)
	if err != nil {
		return fail(aiplug.PlanError(err))
	}
	url := strings.TrimRight(s.DropBase, "/") + DropURLPrefix + tok
	line.Summary = "Made a one-time drop link for a picture"
	line.OK = true
	text := fmt.Sprintf("Upload one picture file (JPEG, PNG, WebP or GIF, at most %d MB) to this link within %d minutes:\n%s\n"+
		"Send it as a POST, either as a form with the file in a field named file (for example: curl -F file=@goblin.png '%s') or as the raw file with its picture type as the Content-Type. "+
		"The answer gives the picture's id; name it as picture on a token block in %s. The link takes one picture and then stops working, and it opens nothing else.",
		BroughtPictureMax>>20, int(dropLife.Minutes()), url, url, toolAsk)
	out := toolResult(id, text, false)
	out.Called = line
	return out
}

// listPictures answers list_pictures, a piece at a time.
func (s *Server) listPictures(ctx context.Context, id json.RawMessage, sess Session, args map[string]string) Outcome {
	line := &CallLine{Tool: toolPictures, Summary: "Listed the campaign's pictures"}
	fail := func(msg string) Outcome {
		out := toolResult(id, "Not answered: "+strings.TrimRight(msg, ".")+".", true)
		line.Note = msg
		out.Called = line
		return out
	}
	if s.Library == nil {
		return fail("the campaign's pictures can't be listed on this Chronicle site")
	}
	if !ownerAsker(sess) {
		return fail("only a key that reads as the campaign's owner can list the campaign's pictures")
	}
	piece := 1
	if p := strings.TrimSpace(args["piece"]); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return fail("piece: a number, like 2")
		}
		piece = n
	}
	list, total, err := s.Library.ListPictures(ctx, sess.Conn.CampaignID, piece, libraryPiece)
	if err != nil {
		return fail("Chronicle couldn't list the pictures just now. Try again in a moment")
	}
	pieces := (total + libraryPiece - 1) / libraryPiece
	var b strings.Builder
	if total == 0 {
		b.WriteString("The campaign has no pictures yet. bring_picture brings one in.")
	} else if len(list) == 0 {
		fmt.Fprintf(&b, "There is no piece %d: the %d pictures fit in %d.", piece, total, pieces)
	} else {
		fmt.Fprintf(&b, "%d files in the campaign's library, newest first, pictures only listed", total)
		if pieces > 1 {
			fmt.Fprintf(&b, " (piece %d of %d; give piece for the next)", piece, pieces)
		}
		b.WriteString(". Each line: id, file name, pages using it.\n")
		for _, p := range list {
			fmt.Fprintf(&b, "- %s · %s · %s\n", p.ID, oneLine(p.Name, 80), usedOn(p.Pages))
		}
		b.WriteString("Look at one with view_picture and id. A token block with picture: <id> makes it a creature's or NPC's picture and token.")
	}
	line.OK = true
	if piece > 1 {
		line.Summary += fmt.Sprintf(", piece %d", piece)
	}
	out := toolResult(id, strings.TrimSpace(b.String()), false)
	out.Called = line
	return out
}

func usedOn(n int) string {
	switch n {
	case 0:
		return "on no page"
	case 1:
		return "on 1 page"
	}
	return fmt.Sprintf("on %d pages", n)
}
