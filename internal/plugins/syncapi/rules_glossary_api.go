package syncapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// maxGlossaryBytes caps what the glossary read may load: a package's rule list
// is a few hundred kilobytes, and an oversized file is refused, not streamed.
const maxGlossaryBytes = 4 << 20

// systemDir finds an installed system's folder and systemKnown says whether
// the id names one; tests replace both.
var (
	systemDir   = systems.Dir
	systemKnown = func(id string) bool { return systems.Find(id) != nil }
)

// GetRulesGlossary serves a system's rules glossary to the Foundry module, so
// a rule reads the same on a Foundry sheet as on a Chronicle page. It is the
// same raw data/rules-glossary.json the page's rule cards read, and answers
// an empty list when the system ships none, so the module degrades quietly.
// Only installed systems are served; a campaign's own uploaded system is not
// looked up here yet, and its sheets simply show no Rules at hand.
// GET /api/v1/campaigns/:id/systems/:systemId/rules-glossary
func (h *APIHandler) GetRulesGlossary(c *echo.Context) error {
	systemID := c.Param("systemId")
	if !systemKnown(systemID) {
		return apperror.NewNotFound("system not found: " + systemID)
	}
	data := readRulesGlossary(systemDir(systemID))
	if data == nil {
		return c.JSON(http.StatusOK, []any{})
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=3600")
	return c.Blob(http.StatusOK, "application/json", data)
}

// readRulesGlossary reads dir/data/rules-glossary.json, or nil when there is
// no folder, no file, or a file too big to be a glossary.
func readRulesGlossary(dir string) []byte {
	if dir == "" {
		return nil
	}
	p := filepath.Clean(filepath.Join(dir, "data", "rules-glossary.json"))
	if !strings.HasPrefix(p, filepath.Clean(dir)+string(os.PathSeparator)) {
		return nil
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() > maxGlossaryBytes {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return data
}
