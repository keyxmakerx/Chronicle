package entities

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// Template limits are the columns' limits: the name and description count
// characters, and the preview HTML fits a TEXT column. A value past a column
// is refused as a bad request on create and update alike, never left for the
// database to fail as an internal error.
func TestContentTemplate_ColumnLimits(t *testing.T) {
	tests := []struct {
		name     string
		tName    string
		desc     string
		html     string
		wantCode int
	}{
		{"long non-Latin name that fits", strings.Repeat("я", 200), "", "", 0},
		{"name past the column", strings.Repeat("я", 201), "", "", http.StatusBadRequest},
		{"long non-Latin description that fits", "T", strings.Repeat("я", 500), "", 0},
		{"description past the column", "T", strings.Repeat("d", 501), "", http.StatusBadRequest},
		{"html that fits a TEXT column", "T", "", strings.Repeat("x", maxContentTemplateHTML), 0},
		{"html past a TEXT column", "T", "", strings.Repeat("x", maxContentTemplateHTML+1), http.StatusBadRequest},
	}
	check := func(t *testing.T, err error, want int) {
		t.Helper()
		if want == 0 {
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			return
		}
		ae, ok := err.(*apperror.AppError)
		if !ok || ae.Code != want {
			t.Fatalf("error = %v, want status %d", err, want)
		}
	}
	for _, tt := range tests {
		t.Run("create "+tt.name, func(t *testing.T) {
			svc := NewContentTemplateService(&mockContentTemplateRepo{}, &mockEntityTypeRepo{})
			_, err := svc.Create(context.Background(), "c1", CreateContentTemplateInput{
				Name: tt.tName, Description: tt.desc, ContentJSON: `{}`, ContentHTML: tt.html,
			})
			check(t, err, tt.wantCode)
		})
		t.Run("update "+tt.name, func(t *testing.T) {
			c1 := "c1"
			repo := &mockContentTemplateRepo{findByIDFn: func(context.Context, int) (*ContentTemplate, error) {
				return &ContentTemplate{ID: 1, CampaignID: &c1, Name: "Old", ContentJSON: `{}`}, nil
			}}
			svc := NewContentTemplateService(repo, &mockEntityTypeRepo{})
			_, err := svc.Update(context.Background(), 1, UpdateContentTemplateInput{
				Name: patch.Of(tt.tName), Description: patch.Of(tt.desc), ContentHTML: patch.Of(tt.html),
			})
			check(t, err, tt.wantCode)
		})
	}
}
