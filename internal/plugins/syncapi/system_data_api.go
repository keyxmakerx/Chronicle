package syncapi

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// maxSystemDataBytes caps one data file read over the API; the largest
// package file is a few megabytes, and a bigger one is refused, not streamed.
const maxSystemDataBytes = 16 << 20

// systemDataFile is the session data route's file-name rule: one plain
// segment ending in .json, so no path can climb out of data/.
var systemDataFile = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*\.json$`)

// systemManifest finds an installed system's manifest; tests replace it.
var systemManifest = systems.Find

// GetSystemData serves an installed system's raw data/<file>.json to the
// Foundry module, the same file a Chronicle page's widgets read. A file the
// manifest keeps for the Director (a Director-only category or director_data)
// is served only to a key whose user is the owner or a Co-DM, as the session
// route serves it only to a Director; anyone else gets the same 404 as a
// missing file.
// GET /api/v1/campaigns/:id/systems/:systemId/data/:file
func (h *APIHandler) GetSystemData(c *echo.Context) error {
	systemID := c.Param("systemId")
	file := c.Param("file")
	if !systemKnown(systemID) || !systemDataFile.MatchString(file) {
		return apperror.NewNotFound("data file not found")
	}
	if m := systemManifest(systemID); m != nil && m.DirectorOnly(strings.TrimSuffix(file, ".json")) {
		key := GetAPIKey(c)
		if key == nil || !h.keyIsDirector(c, key) {
			return apperror.NewNotFound("data file not found")
		}
	}
	data := readSystemData(systemDir(systemID), file)
	if data == nil {
		return apperror.NewNotFound("data file not found")
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=300")
	return c.Blob(http.StatusOK, "application/json", data)
}

// keyIsDirector reports whether the key's own user is the owner or a Co-DM;
// tests replace it through directorCheck.
func (h *APIHandler) keyIsDirector(c *echo.Context, key *APIKey) bool {
	if directorCheck != nil {
		return directorCheck(key)
	}
	return h.actingIsDirector(c.Request().Context(), key.CampaignID, key.UserID)
}

var directorCheck func(*APIKey) bool

// readSystemData reads dir/data/file, or nil when there is no folder, no
// file, or a file over the cap.
func readSystemData(dir, file string) []byte {
	if dir == "" {
		return nil
	}
	p := filepath.Clean(filepath.Join(dir, "data", file))
	if !strings.HasPrefix(p, filepath.Clean(dir)+string(os.PathSeparator)) {
		return nil
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() > maxSystemDataBytes {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return data
}
