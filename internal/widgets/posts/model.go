// Package posts implements the entity posts widget for Chronicle.
// Posts are named content sections attached to entities, displayed below
// the main entry on the entity show page. Each post has its own TipTap
// rich text content, visibility controls, and sort order for drag-to-reorder.
package posts

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

// Post represents a single sub-note/post attached to an entity.
type Post struct {
	ID         string          `json:"id"`
	EntityID   string          `json:"entityId"`
	CampaignID string          `json:"campaignId"`
	Name       string          `json:"name"`
	Entry      json.RawMessage `json:"entry,omitempty"`
	EntryHTML  *string         `json:"entryHtml,omitempty"`
	IsPrivate  bool            `json:"isPrivate"`
	SortOrder  int             `json:"sortOrder"`
	CreatedBy  string          `json:"createdBy"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// CreatePostRequest holds the data submitted when creating a new post.
type CreatePostRequest struct {
	Name      string          `json:"name"`
	Entry     json.RawMessage `json:"entry,omitempty"`
	EntryHTML *string         `json:"entryHtml,omitempty"`
	IsPrivate bool            `json:"isPrivate"`
}

// UpdatePostRequest holds the data submitted when updating a post.
type UpdatePostRequest struct {
	Name      *string         `json:"name,omitempty"`
	Entry     json.RawMessage `json:"entry,omitempty"`
	EntryHTML *string         `json:"entryHtml,omitempty"`
	IsPrivate *bool           `json:"isPrivate,omitempty"`
	// EditorHTML is EntryHTML under the name the shared text editor sends.
	EditorHTML *string `json:"entry_html,omitempty"`
}

// PostChanges names the parts of a post a save changes.
type PostChanges struct {
	Name, Entry, EntryHTML, IsPrivate bool
}

// PostText is a post's body as the shared text editor reads it. Locked tells
// a writer served the player copy that the text is not theirs to change.
type PostText struct {
	Entry     json.RawMessage `json:"entry,omitempty"`
	EntryHTML *string         `json:"entry_html"`
	Locked    bool            `json:"locked,omitempty"`
}

// errEntryShape answers a body that is not an editor document.
var errEntryShape = errors.New("entry must be an editor document")

// openEntry returns a body as the editor document itself. The shared editor
// sends its document as a JSON string; kept that way, nothing that looks
// inside a body, the GM-only filter included, could read it. An empty string
// or null is no body at all.
func openEntry(raw json.RawMessage) (json.RawMessage, error) {
	for range 3 {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			return nil, nil
		}
		if raw[0] != '"' {
			break
		}
		var inner string
		if err := json.Unmarshal(raw, &inner); err != nil {
			return nil, errEntryShape
		}
		raw = json.RawMessage(inner)
	}
	if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
		return nil, errEntryShape
	}
	return raw, nil
}

// ReorderPostsRequest holds the ordered list of post IDs for reordering.
type ReorderPostsRequest struct {
	PostIDs []string `json:"postIds"`
}
