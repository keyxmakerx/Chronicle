// Package tablelimits lets players say what they don't want in the game, and
// ask for a pause while playing, without the Director learning who did.
//
// The privacy rules are the feature. A member's limits are read only by that
// member. A Director reads one list for the table, with no name, count or time
// on it. A pause is stored and sent without the person who asked. See .ai.md
// for every place that must keep to this.
package tablelimits
