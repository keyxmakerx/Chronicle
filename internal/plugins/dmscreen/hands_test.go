package dmscreen

import (
	"context"
	"reflect"
	"testing"
	"time"
)

type fakeHandOwners map[string]HandOwner

func (f fakeHandOwners) HandOwners(context.Context, string, Viewer) (map[string]HandOwner, error) {
	return f, nil
}

type fakeHandPublisher struct{ sent []HandChange }

func (f *fakeHandPublisher) HandChanged(_ string, c HandChange) { f.sent = append(f.sent, c) }

func testHands() (*Hands, *fakeHandPublisher, *time.Time) {
	pub := &fakeHandPublisher{}
	h := NewHands(fakeHandOwners{"ana": {Name: "Ana", Hero: "Quill"}, "tam": {Name: "Tam"}}, pub)
	now := time.Date(2027, 1, 2, 20, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	return h, pub, &now
}

var (
	handDM  = Viewer{UserID: "dm", Role: 3}
	handAna = Viewer{UserID: "ana", Role: 1}
	handTam = Viewer{UserID: "tam", Role: 2}
)

func handIDs(t *testing.T, h *Hands) []string {
	t.Helper()
	list, err := h.List(context.Background(), "c", handDM)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, x := range list {
		out = append(out, x.UserID)
	}
	return out
}

func TestHands_RaiseAnswerAndTellOnce(t *testing.T) {
	h, pub, now := testHands()
	ctx := context.Background()
	for _, v := range []Viewer{handTam, handAna, handAna} {
		if err := h.SetMine(ctx, "c", v, true); err != nil {
			t.Fatal(err)
		}
		*now = now.Add(time.Minute)
	}
	if got := handIDs(t, h); !reflect.DeepEqual(got, []string{"tam", "ana"}) {
		t.Fatalf("oldest first: %v", got)
	}
	if !h.Mine("c", handAna) || h.Mine("other", handAna) {
		t.Fatal("a hand belongs to one campaign")
	}
	if err := h.Set(ctx, "c", handDM, "ana", false, true); err != nil {
		t.Fatal(err)
	}
	// Foundry repeating what Chronicle just said changes nothing.
	if err := h.Set(ctx, "c", handDM, "ana", false, false); err != nil {
		t.Fatal(err)
	}
	want := []HandChange{{UserID: "tam", Up: true}, {UserID: "ana", Up: true}, {UserID: "ana", Go: true}}
	if !reflect.DeepEqual(pub.sent, want) {
		t.Fatalf("sent %+v, want %+v", pub.sent, want)
	}
}

func TestHands_WhoMayDoWhat(t *testing.T) {
	h, pub, _ := testHands()
	ctx := context.Background()
	if _, err := h.List(ctx, "c", handAna); err == nil {
		t.Error("a player read everyone's hands")
	}
	if err := h.Set(ctx, "c", handAna, "tam", false, true); err == nil {
		t.Error("a player answered a hand")
	}
	if err := h.SetMine(ctx, "c", handDM, true); err == nil {
		t.Error("the Director raised a hand to themselves")
	}
	if err := h.SetMine(ctx, "c", Viewer{UserID: "codm", Role: 1}, true); err == nil {
		t.Error("a co-DM looking as a player raised a hand")
	}
	if err := h.Set(ctx, "c", handDM, "stranger", true, false); err == nil {
		t.Error("a hand went up for someone outside the campaign")
	}
	if len(pub.sent) != 0 {
		t.Errorf("sent %+v", pub.sent)
	}
}

func TestHands_LeftUpIsGoneByNextTime(t *testing.T) {
	h, _, now := testHands()
	if err := h.SetMine(context.Background(), "c", handAna, true); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(handLasts + time.Second)
	if got := handIDs(t, h); len(got) != 0 || h.Mine("c", handAna) {
		t.Fatalf("still up: %v", got)
	}
}
