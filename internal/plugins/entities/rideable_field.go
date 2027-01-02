package entities

// RideableFieldKey marks a creature page as one a rider may climb onto. The
// Foundry module sets it from the Director's saddle button and reads it
// before it offers a seat, so only creatures marked here carry riders. It is
// a core key, not a game system's field: riding works the same on every
// system, and no category has to declare it.
const RideableFieldKey = "rideable"

// checkRideable stores a false mark as cleared, so "not a mount" has one
// spelling. Any other value is left alone: field keys come from labels, so a
// category may have its own "Rideable" field holding text, and refusing that
// would lock the page. The module treats only true as a mount.
func checkRideable(incoming map[string]any) {
	if b, ok := incoming[RideableFieldKey].(bool); ok && !b {
		incoming[RideableFieldKey] = nil
	}
}
