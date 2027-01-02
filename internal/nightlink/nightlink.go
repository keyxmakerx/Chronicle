// Package nightlink builds the in-app address of one game night. A night lives
// in the logbook; every page that links to one asks here, so the address has one
// shape. Links already stored or mailed keep the older /sessions/:sid shape,
// which answers with a redirect to this one.
package nightlink

import "net/url"

// Href is the logbook opened at a night. date (YYYY-MM-DD) names one night of a
// series and may be ""; write opens the recap ready to type.
func Href(campaignID, sessionID, date string, write bool) string {
	q := "night=" + url.QueryEscape(sessionID)
	if date != "" {
		q += "&date=" + url.QueryEscape(date)
	}
	if write {
		q += "&write=1"
	}
	return "/campaigns/" + url.PathEscape(campaignID) + "/logbook?" + q
}
