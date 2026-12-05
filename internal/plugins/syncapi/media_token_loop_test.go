package syncapi

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// The Foundry module downloads a moving token the way it downloads a picture:
// GET /media/:mediaID names the file, and its url is the signed loop link.
func TestMediaAPI_TokenLoopLink(t *testing.T) {
	campID := "camp-1"
	key := &APIKey{ID: 7, CampaignID: campID, UserID: "foundry-key-owner"}
	newHandler := func(f *media.MediaFile) *MediaAPIHandler {
		h := NewMediaAPIHandler(&stubSyncSvcForRole{}, &stubMediaSvcOwnerGate{f: f})
		h.SetCampaignService(&stubCampaignSvcForRole{getMemberFn: memberWithRole(campaigns.RoleOwner)})
		h.SetURLSigner(media.NewURLSigner("secret"))
		return h
	}

	t.Run("a loop gets the loop route", func(t *testing.T) {
		loop := &media.MediaFile{ID: "med-1", CampaignID: &campID, UsageType: media.UsageTokenLoop, MimeType: media.MimeWebMVideo}
		c, rec := newMediaAPIContext(key)
		if err := newHandler(loop).GetMedia(c); err != nil {
			t.Fatalf("GetMedia: %v", err)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"url":"/media/loops/med-1?expires=`) || !strings.Contains(body, `"mime_type":"video/webm"`) {
			t.Errorf("response = %s", body)
		}
	})
	t.Run("a picture keeps /media/", func(t *testing.T) {
		pic := &media.MediaFile{ID: "med-1", CampaignID: &campID, UsageType: media.UsageEntityImage, MimeType: "image/png"}
		c, rec := newMediaAPIContext(key)
		if err := newHandler(pic).GetMedia(c); err != nil {
			t.Fatalf("GetMedia: %v", err)
		}
		if !strings.Contains(rec.Body.String(), `"url":"/media/med-1?expires=`) {
			t.Errorf("response = %s", rec.Body.String())
		}
	})
	t.Run("a loop of another campaign is a 404", func(t *testing.T) {
		other := "camp-2"
		loop := &media.MediaFile{ID: "med-1", CampaignID: &other, UsageType: media.UsageTokenLoop}
		c, _ := newMediaAPIContext(key)
		if err := newHandler(loop).GetMedia(c); apperror.SafeCode(err) != http.StatusNotFound {
			t.Errorf("want 404, got %v", err)
		}
	})
}

// The key-authenticated upload does not take a moving token: it names no page
// and answers to no page's upload rule.
func TestMediaAPI_UploadRefusesTokenLoop(t *testing.T) {
	campID := "camp-1"
	key := &APIKey{ID: 7, CampaignID: campID, UserID: "foundry-key-owner"}
	h := NewMediaAPIHandler(&stubSyncSvcForRole{}, &stubMediaSvcOwnerGate{})
	h.SetCampaignService(&stubCampaignSvcForRole{getMemberFn: memberWithRole(campaigns.RoleOwner)})
	body, ctype := multipartBody(t, map[string]string{"usage_type": media.UsageTokenLoop}, "file", "loop.webm", []byte("x"))
	c, _ := newMediaAPIContext(key)
	c.Request().Body = nopCloser(body)
	c.Request().Header.Set("Content-Type", ctype)
	err := h.UploadMedia(c)
	if apperror.SafeCode(err) != http.StatusBadRequest {
		t.Errorf("want 400, got %v", err)
	}
}

func multipartBody(t *testing.T, fields map[string]string, fileField, fileName string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile(fileField, fileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func nopCloser(b *bytes.Buffer) io.ReadCloser { return io.NopCloser(b) }
