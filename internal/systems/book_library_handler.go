package systems

import (
	"net/http"
	"net/url"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// libraryFor builds the rules library for the reader asking, who is a
// Director only when the campaign says so and has not asked for the player
// view (viewerBookTarget).
func (h *SystemHandler) libraryFor(c *echo.Context, sysDir string, m *SystemManifest, director bool) (*library, error) {
	kinds, campaignName := h.bookKinds(c, director)
	l, err := buildLibrary(libraryInput{sysDir: sysDir, manifest: m, director: director, kinds: kinds, campaignName: campaignName})
	if err != nil {
		return nil, apperror.NewNotFound("the rules library could not be opened")
	}
	return l, nil
}

// BookLibraryAPI lists the rules library: each kind of rule with its entries
// and how many data entries use each. Players get what their own book lists.
// GET /campaigns/:id/systems/:mod/book/library
func (h *SystemHandler) BookLibraryAPI(c *echo.Context) error {
	sysDir, manifest, director, err := h.viewerBookTarget(c)
	if err != nil {
		return err
	}
	l, err := h.libraryFor(c, sysDir, manifest, director)
	if err != nil {
		return err
	}
	kinds := l.kinds
	if kinds == nil {
		kinds = []LibraryKind{}
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, map[string]any{"kinds": kinds})
}

// BookLibraryEntryAPI returns one rule in full, with the data entries that
// use it and the page of the reader's book that treats it.
// GET /campaigns/:id/systems/:mod/book/library/:cat/:slug
func (h *SystemHandler) BookLibraryEntryAPI(c *echo.Context) error {
	b, sysDir, manifest, director, err := h.viewerBook(c)
	if err != nil {
		return err
	}
	l, err := h.libraryFor(c, sysDir, manifest, director)
	if err != nil {
		return err
	}
	i, ok := l.find(c.Param("cat"), c.Param("slug"))
	if !ok {
		return apperror.NewNotFound("the library has no such rule")
	}
	out := l.detail(i)
	if g := h.yourPages(c, director, l.rules[i].cat, l.rules[i].slug); g != nil {
		// First, because the tab row scrolls sideways and a campaign's own
		// pages are what its reader most wants to find.
		out.UsedBy = append([]LibraryUseGroup{*g}, out.UsedBy...)
	}
	out.Book = bookPlace(b, l.glossCat, l.rules[i], func() (*indexEntries, error) {
		return h.readerIndex(c, sysDir, manifest, l.glossCat, director)
	})
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, out)
}

// rulesRoot is the Rules page of the system being read, the address a rule
// link opens and the base of its preview address.
func rulesRoot(c *echo.Context) string {
	return "/campaigns/" + url.PathEscape(c.Param("id")) + "/systems/" + url.PathEscape(c.Param("mod"))
}

// BookLibraryFindAPI searches the rules by name for the editor's @ picker.
// It reads the reader's own library, so a player is never offered a rule
// only Directors can see.
// GET /campaigns/:id/systems/:mod/book/library/find?q=
func (h *SystemHandler) BookLibraryFindAPI(c *echo.Context) error {
	sysDir, manifest, director, err := h.viewerBookTarget(c)
	if err != nil {
		return err
	}
	l, err := h.libraryFor(c, sysDir, manifest, director)
	if err != nil {
		return err
	}
	q := c.QueryParam("q")
	if len(q) > 100 {
		q = q[:100]
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, map[string]any{"results": l.search(q, rulesRoot(c))})
}

// BookLibraryPreviewAPI is the hover card of one rule, in the page preview's
// shape.
// GET /campaigns/:id/systems/:mod/book/library/:cat/:slug/preview
func (h *SystemHandler) BookLibraryPreviewAPI(c *echo.Context) error {
	b, sysDir, manifest, director, err := h.viewerBook(c)
	if err != nil {
		return err
	}
	l, err := h.libraryFor(c, sysDir, manifest, director)
	if err != nil {
		return err
	}
	i, ok := l.find(c.Param("cat"), c.Param("slug"))
	if !ok {
		return apperror.NewNotFound("the library has no such rule")
	}
	place := bookPlace(b, l.glossCat, l.rules[i], func() (*indexEntries, error) {
		return h.readerIndex(c, sysDir, manifest, l.glossCat, director)
	})
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, l.preview(i, place))
}
