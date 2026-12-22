package armory

import "testing"

// A line stored as text keeps its count and notes through a move.
func TestParseCarriedReadsTextMetadata(t *testing.T) {
	q, fields := parseCarried([]byte(`"{\"quantity\":4,\"notes\":\"x\"}"`))
	if q != 4 || string(fields["notes"]) != `"x"` {
		t.Errorf("quantity %d, fields %v", q, fields)
	}
}
