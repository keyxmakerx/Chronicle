package ai_workspace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// sourceKind remembers the write source its Apply ran under.
type sourceKind struct {
	titledKind
	got *changesource.Source
}

func (k sourceKind) Apply(ctx context.Context, _ string, _ records.Actor, _ records.Record) error {
	s, _ := changesource.From(ctx)
	*k.got = s
	return nil
}

// An applied import writes through the AI door as the owner who applied it,
// so sheet and page histories name them and say it came from their AI.
func TestImport_CommitWritesAsTheOwnersAI(t *testing.T) {
	var got changesource.Source
	h := NewHandler(nil)
	h.SetImportLookup(&stubLookup{})
	h.SetImportCommitter(importer.NewCommitter(nil))
	h.SetRecords(records.NewRegistry(sourceKind{got: &got}))
	form := url.Values{"markdown_source": {"---\nkind: look\npage: Frost blade\n---\n"}, "rec_0_include": {"on"}}
	req := httptest.NewRequest(http.MethodPost, "/campaigns/camp-1/ai-workspace/import/commit", strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	c := echo.New().NewContext(req, httptest.NewRecorder())
	ownerCtx(c)
	if err := h.CommitImport(c); err != nil {
		t.Fatal(err)
	}
	if got.Kind != changesource.KindAI || got.UserID != "user-1" {
		t.Errorf("write source = %+v, want the AI door as user-1", got)
	}
}
