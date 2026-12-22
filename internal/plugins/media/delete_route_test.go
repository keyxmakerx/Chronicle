package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

type deleteSpy struct {
	MediaService
	file           *MediaFile
	deleted, trash int
}

func (s *deleteSpy) GetByID(context.Context, string) (*MediaFile, error) { return s.file, nil }
func (s *deleteSpy) Delete(context.Context, string) error                { s.deleted++; return nil }
func (s *deleteSpy) DeleteCampaignMedia(context.Context, string, string) error {
	s.trash++
	return nil
}

type memberList struct {
	MemberChecker
	member bool
}

func (m memberList) IsCampaignMember(string, string) bool { return m.member }

// An uploader who has left cannot remove a campaign's file, and a campaign
// file goes to the Trash rather than being deleted outright.
func TestDeleteRouteMembershipAndTrash(t *testing.T) {
	camp := "camp-1"
	cases := []struct {
		name          string
		campaign      *string
		usage         string
		member, admin bool
		code          int
		deleted       int
		trashed       int
	}{
		{"left the campaign", &camp, UsageEntityImage, false, false, 404, 0, 0},
		{"member", &camp, UsageEntityImage, true, false, 200, 0, 1},
		{"site admin", &camp, UsageEntityImage, false, true, 200, 0, 1},
		{"member's note picture", &camp, UsageNoteImage, true, false, 200, 1, 0},
		{"left, note picture", &camp, UsageNoteImage, false, false, 404, 0, 0},
		{"no campaign", nil, UsageAvatar, false, false, 200, 1, 0},
	}
	for _, tc := range cases {
		spy := &deleteSpy{file: &MediaFile{ID: "f", CampaignID: tc.campaign, UploadedBy: "user-1", UsageType: tc.usage}}
		h := NewHandler(spy)
		h.SetMemberChecker(memberList{member: tc.member})
		e := echo.New()
		c := e.NewContext(httptest.NewRequest(http.MethodDelete, "/media/f", nil), httptest.NewRecorder())
		auth.SetSession(c, &auth.Session{UserID: "user-1", IsAdmin: tc.admin})
		code := 200
		if err := h.Delete(c); err != nil {
			code = apperror.SafeCode(err)
		}
		if code != tc.code || spy.deleted != tc.deleted || spy.trash != tc.trashed {
			t.Errorf("%s: code %d deleted %d trashed %d, want %d %d %d",
				tc.name, code, spy.deleted, spy.trash, tc.code, tc.deleted, tc.trashed)
		}
	}
}
