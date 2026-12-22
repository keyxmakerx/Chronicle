package entities

import "testing"

// Weather by place and the party's stance work from these fields, so a genre
// that renames Location or Character still has to carry them somewhere.
func TestGenrePresets_CarryClimateAndStance(t *testing.T) {
	for _, p := range GenrePresets() {
		t.Run(p.ID, func(t *testing.T) {
			var climate, stance, truth int
			for _, et := range p.Types {
				seen := map[string]bool{}
				for _, f := range et.Fields {
					if seen[f.Key] {
						t.Errorf("%s has two fields keyed %q", et.Slug, f.Key)
					}
					seen[f.Key] = true
					switch {
					case f.Type == FieldTypeClimate:
						climate++
					case f.Key == StanceKey && !f.GMOnly:
						stance++
					case f.Key == StanceTruthKey && f.GMOnly:
						truth++
					}
				}
			}
			if climate != 1 || stance != 1 || truth != 1 {
				t.Errorf("climate fields %d, stance %d, GM-only truth %d; want one of each", climate, stance, truth)
			}
		})
	}
}
