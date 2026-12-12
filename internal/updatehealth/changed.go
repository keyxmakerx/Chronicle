package updatehealth

// Changed is the list of features this release changed that people use.
//
// A pull request that changes such a feature adds an entry here: a new ID
// (counts are kept under it, so a changed feature changed again takes a new
// ID), the name a site admin knows it by, the routes that serve it, and a page
// to try it. An entry whose feature has passed on Site admin Home can be
// removed. internal/wire checks that every route here is a real route.
var Changed = []Feature{
	{
		ID:   "page-menu-2026-11",
		Name: "The page's three-dots menu",
		Routes: []string{
			"POST /campaigns/:id/entities/:eid/clone",
			"GET /campaigns/:id/entities/:eid/history",
			"DELETE /campaigns/:id/entities/:eid",
		},
		Try: "/campaigns",
	},
	{
		ID:     "crafting-2026-11",
		Name:   "Crafting",
		Routes: []string{"/campaigns/:id/crafting*"},
		Try:    "/campaigns",
	},
	{
		ID:     "your-ai-page-2026-11",
		Name:   "The Your AI page",
		Routes: []string{"GET /campaigns/:id/ai", "GET /campaigns/:id/ai/activity"},
		Try:    "/campaigns",
	},
	{
		ID:     "admin-ai-helper-2026-11",
		Name:   "Site admin's AI helper",
		Routes: []string{"/admin/diagnostics/workspace*"},
		Try:    "/admin/diagnostics/workspace",
	},
	{
		ID:     "leave-campaign-2026-11",
		Name:   "Leaving a campaign",
		Routes: []string{"POST /campaigns/:id/leave"},
		Try:    "/campaigns",
	},
	{
		ID:   "put-on-a-page-2026-11",
		Name: "Put on a page, from Game & features",
		Routes: []string{
			"GET /campaigns/:id/entity-types/placement",
			"POST /campaigns/:id/entity-types/:etid/layout/blocks",
		},
		Try: "/campaigns",
	},
	{
		ID:     "dm-screen-fights-phone-2026-11",
		Name:   "The DM Screen's Fight card and phone lines",
		Routes: []string{"GET /campaigns/:id/dm-screen", "GET /campaigns/:id/encounter-run", "GET /campaigns/:id/dm-screen/adventures/pages"},
		Try:    "/campaigns",
	},
	{
		ID:     "sun-styles-2026-12",
		Name:   "Sun styles in the calendar's sky",
		Routes: []string{"PUT /campaigns/:id/calendars/:calid/sun"},
		Try:    "/campaigns",
	},
	{
		ID:     "drawn-stand-ins-2026-12",
		Name:   "Drawn stand-in pictures for NPCs and creatures",
		Routes: []string{"GET /campaigns/:id/entities/:eid"},
		Try:    "/campaigns",
	},
	{
		ID:     "timelines-maps-dialog-2026-12",
		Name:   "New timeline and new map dialogs",
		Routes: []string{"POST /campaigns/:id/timelines", "POST /campaigns/:id/maps"},
		Try:    "/campaigns",
	},
	{
		ID:     "category-pages-unboxed-2026-12",
		Name:   "Category pages in the Annals look",
		Routes: []string{"GET /campaigns/:id/:typeSlug"},
		Try:    "/campaigns",
	},
}
