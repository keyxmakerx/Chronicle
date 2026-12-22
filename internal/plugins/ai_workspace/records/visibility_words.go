package records

// playersSee ends a review line with whether players will see what a row
// makes, so hidden or shown is never left to the default unsaid.
func playersSee(dmOnly bool) string {
	if dmOnly {
		return ", hidden from players"
	}
	return ", players see it"
}
