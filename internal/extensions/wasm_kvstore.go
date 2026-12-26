package extensions

import (
	"context"
	"encoding/json"
	"fmt"
)

// kvStoreNamespace is the extension_data namespace used for WASM KV storage.
const kvStoreNamespace = "wasm_kv"

// extensionDataKVStore implements KVStore using the existing extension_data table.
// Each key-value pair is stored with namespace "wasm_kv", scoped per campaign
// and extension. This reuses the existing infrastructure without new tables.
//
// A plugin is known to its host by its manifest id, while the table's rows
// belong to the installed extension's own id, so every call looks that up.
type extensionDataKVStore struct {
	repo ExtensionRepository
}

// NewKVStore creates a KV store backed by the extension_data repository.
func NewKVStore(repo ExtensionRepository) KVStore {
	return &extensionDataKVStore{repo: repo}
}

// rowID is the installed extension's id for a manifest id.
func (s *extensionDataKVStore) rowID(ctx context.Context, extID string) (string, error) {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return "", err
	}
	if ext == nil {
		return "", fmt.Errorf("extension %q is not installed", extID)
	}
	return ext.ID, nil
}

// Get retrieves a value by key for a campaign+extension.
func (s *extensionDataKVStore) Get(ctx context.Context, campaignID, extID, key string) (json.RawMessage, error) {
	id, err := s.rowID(ctx, extID)
	if err != nil {
		return nil, err
	}
	data, err := s.repo.GetData(ctx, campaignID, id, kvStoreNamespace, key)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return json.RawMessage("null"), nil
	}
	return data.DataValue, nil
}

// Set stores a key-value pair for a campaign+extension.
func (s *extensionDataKVStore) Set(ctx context.Context, campaignID, extID, key string, value json.RawMessage) error {
	id, err := s.rowID(ctx, extID)
	if err != nil {
		return err
	}
	return s.repo.SetData(ctx, &ExtensionData{
		CampaignID:  campaignID,
		ExtensionID: id,
		Namespace:   kvStoreNamespace,
		DataKey:     key,
		DataValue:   value,
	})
}

// Delete removes a key-value pair for a campaign+extension.
func (s *extensionDataKVStore) Delete(ctx context.Context, campaignID, extID, key string) error {
	id, err := s.rowID(ctx, extID)
	if err != nil {
		return err
	}
	return s.repo.DeleteDataByKey(ctx, campaignID, id, kvStoreNamespace, key)
}
