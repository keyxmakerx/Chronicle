package relations

import (
	"context"
	"encoding/json"
	"testing"
)

// A price edit made from a page loaded before a sale keeps the sold count,
// including a sale that lands between the merge's read and write.
func TestMergeMetadataKeepsWhatItWasNotSent(t *testing.T) {
	stored := json.RawMessage(`{"price":5,"quantity":3,"today":true}`)
	var written json.RawMessage
	tries := 0
	repo := &mockRelationRepo{
		findByIDFn: func(context.Context, int) (*Relation, error) {
			return &Relation{ID: 7, Metadata: stored}, nil
		},
	}
	repo.updateIfFn = func() (bool, error) {
		tries++
		if tries == 1 {
			stored = json.RawMessage(`{"price":5,"quantity":2,"today":true}`)
			return false, nil
		}
		return true, nil
	}
	svc := NewRelationService(captureRepo{repo, &written})

	changes := map[string]json.RawMessage{"price": json.RawMessage(`9`), "today": json.RawMessage(`null`)}
	if err := svc.MergeMetadata(context.Background(), 7, changes); err != nil {
		t.Fatal(err)
	}
	if got, want := string(written), `{"price":9,"quantity":2}`; got != want {
		t.Errorf("written = %s, want %s", got, want)
	}

	repo.updateIfFn = func() (bool, error) { return false, nil }
	if err := svc.MergeMetadata(context.Background(), 7, changes); err == nil {
		t.Error("a write that never lands reported success")
	}
}

type captureRepo struct {
	*mockRelationRepo
	written *json.RawMessage
}

func (c captureRepo) UpdateMetadataIf(ctx context.Context, id int, expected, next json.RawMessage) (bool, error) {
	ok, err := c.mockRelationRepo.UpdateMetadataIf(ctx, id, expected, next)
	if ok {
		*c.written = next
	}
	return ok, err
}
