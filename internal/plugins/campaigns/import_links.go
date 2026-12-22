// Package campaigns — import_links.go points what an imported campaign says
// about its own pages at the pages the import made.
package campaigns

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

const uuidShape = `[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`

var (
	pageAddressRe = regexp.MustCompile(`/campaigns/` + uuidShape + `/entities/(` + uuidShape + `)`)
	anyUUIDRe     = regexp.MustCompile(uuidShape)
	// blockCategoryRe is a home block's category, a number or the same in quotes.
	blockCategoryRe = regexp.MustCompile(`("entity_type_id"\s*:\s*"?)(\d+)`)
)

// remapBlockCategories points a home layout's category blocks at the restored
// categories. One that did not come back is left as it is, and its block shows
// the owner nothing found.
func (m *IDMap) remapBlockCategories(raw json.RawMessage) json.RawMessage {
	return blockCategoryRe.ReplaceAllFunc(raw, func(match []byte) []byte {
		p := blockCategoryRe.FindSubmatch(match)
		old, err := strconv.Atoi(string(p[2]))
		if err != nil || m.EntityTypeIDs[old] == 0 {
			return match
		}
		return strconv.AppendInt(slices.Clone(p[1]), int64(m.EntityTypeIDs[old]), 10)
	})
}

// RemapPageIDs rewrites every page id in text that this import gave a new one,
// in links, link addresses and stored data alike. A page's address also gets
// the new campaign's id: left alone it would open the campaign the file came
// from. An id with no restored page is left as it is.
func (m *IDMap) RemapPageIDs(text string) string {
	text = pageAddressRe.ReplaceAllStringFunc(text, func(address string) string {
		newID, ok := m.EntityIDs[pageAddressRe.FindStringSubmatch(address)[1]]
		if !ok {
			return address
		}
		return "/campaigns/" + m.CampaignID + "/entities/" + newID
	})
	return anyUUIDRe.ReplaceAllStringFunc(text, func(id string) string {
		if newID, ok := m.EntityIDs[id]; ok {
			return newID
		}
		return id
	})
}

// remapPageReferences rewrites page ids in every section still to be imported
// once the pages themselves are in. Pages and categories are left alone: their
// importer has already done its own.
func remapPageReferences(data *CampaignExport, idMap *IDMap) error {
	if len(idMap.EntityIDs) == 0 {
		return nil
	}
	rest := *data
	rest.EntityTypes, rest.Entities, rest.Media = nil, nil, nil
	raw, err := json.Marshal(&rest)
	if err != nil {
		return fmt.Errorf("encode export for page links: %w", err)
	}
	var remapped CampaignExport
	if err := json.Unmarshal([]byte(idMap.RemapPageIDs(string(raw))), &remapped); err != nil {
		return fmt.Errorf("decode export after page links: %w", err)
	}
	remapped.EntityTypes, remapped.Entities, remapped.Media = data.EntityTypes, data.Entities, data.Media
	*data = remapped

	// A section that looks a page up by its old id now holds the new one, so
	// a new id stands for itself.
	newIDs := make([]string, 0, len(idMap.EntityIDs))
	for _, id := range idMap.EntityIDs {
		newIDs = append(newIDs, id)
	}
	for _, id := range newIDs {
		idMap.EntityIDs[id] = id
	}
	return nil
}
