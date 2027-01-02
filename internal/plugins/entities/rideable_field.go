package entities

import (
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// RideableFieldKey marks a creature page as one a rider may climb onto. The
// Foundry module sets it from the Director's saddle button and reads it
// before it offers a seat, so only creatures marked here carry riders. It is
// a core key, not a game system's field: riding works the same on every
// system, and no category has to declare it.
const RideableFieldKey = "rideable"

// checkRideable lets the mark hold only true, or nothing. False is stored as
// nothing, so "not a mount" has one spelling and a page never keeps a stray
// false that a later reader would have to tell apart from absent.
func checkRideable(incoming map[string]any) error {
	v, carried := incoming[RideableFieldKey]
	if !carried || v == nil {
		return nil
	}
	b, ok := v.(bool)
	if !ok {
		return apperror.NewBadRequest(fmt.Sprintf("%q takes true, false or null", RideableFieldKey))
	}
	if !b {
		incoming[RideableFieldKey] = nil
	}
	return nil
}
