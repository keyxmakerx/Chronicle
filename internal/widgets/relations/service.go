package relations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/relmeta"
)

// RelationService defines the business logic contract for entity relation
// operations. Handlers call these methods -- they never touch the repository
// directly.
type RelationService interface {
	// Create validates input and creates a bi-directional relation between
	// two entities. Both the forward (A→B) and reverse (B→A) directions are
	// created atomically. Returns the forward relation.
	Create(ctx context.Context, campaignID, sourceEntityID, targetEntityID, relationType, reverseRelationType, createdBy string, metadata json.RawMessage, dmOnly ...bool) (*Relation, error)

	// ListByEntity returns all relations originating from the given entity,
	// enriched with target entity display data. campaignID scopes the query
	// (defense-in-depth against cross-campaign reads).
	ListByEntity(ctx context.Context, campaignID, entityID string) ([]Relation, error)

	// Delete removes a relation and its reverse direction. Both directions
	// are removed to maintain bi-directional consistency.
	Delete(ctx context.Context, id int) error

	// GetByID retrieves a single relation by ID.
	GetByID(ctx context.Context, id int) (*Relation, error)

	// GetCommonTypes returns the predefined relation type pairs for the
	// frontend UI suggestion list.
	GetCommonTypes() []RelationTypePair

	// UpdateMetadata updates the metadata JSON for a relation.
	// Used by the shop inventory widget to update price/quantity/stock.
	UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error

	// MergeMetadata changes only the keys given (a null value removes its
	// key), keeping what anyone else wrote to the others meanwhile.
	MergeMetadata(ctx context.Context, id int, changes map[string]json.RawMessage) error

	// UpdateMetadataIf updates the metadata only while it still equals
	// expected, reporting whether it wrote.
	UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error)

	// GetGraphData returns the relations graph data (nodes + edges) for a
	// campaign. Used by the relations graph visualization widget.
	// When includeDmOnly is false, dm_only relations are excluded from the graph.
	GetGraphData(ctx context.Context, campaignID string, includeDmOnly bool) (*GraphData, error)

	// GetFilteredGraphData returns graph data with filtering, mention edges,
	// local graph (BFS), and orphan detection support. viewerRole + userID drive
	// the per-viewer entity-visibility filter: nodes the viewer cannot see (and
	// their edges) are dropped unless includeDmOnly (owner/DM) is set.
	GetFilteredGraphData(ctx context.Context, campaignID string, filter GraphFilter, includeDmOnly bool, viewerRole int, userID string) (*GraphData, error)

	// SetMentionLinkProvider injects the mention link provider for graph
	// visualization. Called during app wiring.
	SetMentionLinkProvider(p MentionLinkProvider)

	// SetEntityViewFilter injects the entity-visibility filter used to hide
	// private-entity nodes from the graph. Called during app wiring.
	SetEntityViewFilter(f EntityViewFilter)

	// SetEventPublisher injects the publisher that announces relation
	// writes to live clients and the sync change feed. Called during app
	// wiring; without one, writes are silent.
	SetEventPublisher(p RelationEventPublisher)

	// SetListingObserver injects the callback told whenever a shop listing
	// ("sells" / "sold by") is written or removed, so the page behind a
	// shop good can follow who may see it. Called during app wiring.
	SetListingObserver(o ListingObserver)
}

// ListingObserver is told, for each end of a shop listing, that the
// listing changed. An error from a write inside a transaction rolls it back.
type ListingObserver func(ctx context.Context, campaignID, entityID string) error

// Relation types a shop listing is stored with, forward and reverse.
const (
	listingForward = "sells"
	listingReverse = "sold by"
)

// Relation event types passed to RelationEventPublisher.
const (
	RelationEventCreated         = "created"
	RelationEventDeleted         = "deleted"
	RelationEventMetadataUpdated = "metadata_updated"
)

// RelationEventPublisher announces a write to one relation row. Each
// direction of a pair is its own row and its own event, so a listener keyed
// on the row's source entity (a Foundry character's inventory) sees every
// change to that entity's relations. Implemented by a WebSocket adapter in
// routes.go.
type RelationEventPublisher interface {
	PublishRelationEvent(eventType string, rel *Relation)
}

// relationService implements RelationService with validation and
// bi-directional relation management.
type relationService struct {
	repo             RelationRepository
	mentionProvider  MentionLinkProvider
	entityViewFilter EntityViewFilter
	publisher        RelationEventPublisher
	listing          ListingObserver
}

// SetListingObserver implements RelationService.
func (s *relationService) SetListingObserver(o ListingObserver) { s.listing = o }

// notifyListing tells the observer about both ends of a shop listing.
func (s *relationService) notifyListing(ctx context.Context, rel *Relation) error {
	if s.listing == nil || rel == nil || (rel.RelationType != listingForward && rel.RelationType != listingReverse) {
		return nil
	}
	for _, id := range []string{rel.SourceEntityID, rel.TargetEntityID} {
		if err := s.listing(ctx, rel.CampaignID, id); err != nil {
			return err
		}
	}
	return nil
}

// SetEventPublisher implements RelationService.
func (s *relationService) SetEventPublisher(p RelationEventPublisher) {
	s.publisher = p
}

// publish announces a write when a publisher is wired.
func (s *relationService) publish(eventType string, rel *Relation) {
	if s.publisher != nil && rel != nil {
		s.publisher.PublishRelationEvent(eventType, rel)
	}
}

// publishByID re-reads a row after a metadata write so the event carries
// its source entity and campaign. The read happens only when a publisher is
// wired; a failed read loses the live event but never the write.
func (s *relationService) publishByID(ctx context.Context, eventType string, id int) {
	if s.publisher == nil {
		return
	}
	rel, err := s.repo.FindByID(ctx, id)
	if err != nil {
		slog.Warn("relation written but not announced", slog.Int("relation_id", id), slog.Any("error", err))
		return
	}
	s.publish(eventType, rel)
}

// NewRelationService creates a new RelationService backed by the given
// repository.
func NewRelationService(repo RelationRepository) RelationService {
	return &relationService{repo: repo}
}

// Create validates input and creates a bi-directional relation.
//
// Steps:
//  1. Validate that source != target (no self-relations).
//  2. Validate relation type is not empty.
//  3. If no reverse type specified, use the same type (symmetric relation).
//  4. Create forward relation: source → target with relationType.
//  5. Create reverse relation: target → source with reverseRelationType.
//
// If the reverse already exists (e.g., due to a prior incomplete creation),
// the duplicate is silently ignored via the unique constraint.
func (s *relationService) Create(ctx context.Context, campaignID, sourceEntityID, targetEntityID, relationType, reverseRelationType, createdBy string, metadata json.RawMessage, dmOnly ...bool) (*Relation, error) {
	// Validate: no self-relations.
	if sourceEntityID == targetEntityID {
		return nil, apperror.NewBadRequest("an entity cannot have a relation with itself")
	}

	// Validate: relation type is required.
	relationType = strings.TrimSpace(relationType)
	if relationType == "" {
		return nil, apperror.NewBadRequest("relation type is required")
	}

	// Enforce maximum length on relation type labels.
	if len(relationType) > 100 {
		return nil, apperror.NewBadRequest("relation type must be 100 characters or fewer")
	}

	// If no reverse type specified, use the same type (symmetric relation).
	reverseRelationType = strings.TrimSpace(reverseRelationType)
	if reverseRelationType == "" {
		reverseRelationType = relationType
	}
	if len(reverseRelationType) > 100 {
		return nil, apperror.NewBadRequest("reverse relation type must be 100 characters or fewer")
	}

	// Resolve the variadic dmOnly parameter.
	isDmOnly := false
	if len(dmOnly) > 0 {
		isDmOnly = dmOnly[0]
	}

	metadata, err := objectMetadata(metadata)
	if err != nil {
		return nil, err
	}

	// Create forward relation: source → target.
	forward := &Relation{
		CampaignID:          campaignID,
		SourceEntityID:      sourceEntityID,
		TargetEntityID:      targetEntityID,
		RelationType:        relationType,
		ReverseRelationType: reverseRelationType,
		Metadata:            metadata,
		DmOnly:              isDmOnly,
		CreatedBy:           createdBy,
	}
	if err := s.repo.Create(ctx, forward); err != nil {
		return nil, err
	}

	// Create reverse relation: target → source.
	// The reverse's "relation_type" is the forward's "reverse_relation_type",
	// and its "reverse_relation_type" is the forward's "relation_type".
	reverse := &Relation{
		CampaignID:          campaignID,
		SourceEntityID:      targetEntityID,
		TargetEntityID:      sourceEntityID,
		RelationType:        reverseRelationType,
		ReverseRelationType: relationType,
		DmOnly:              isDmOnly,
		CreatedBy:           createdBy,
	}
	if err := s.repo.Create(ctx, reverse); err != nil {
		// If the reverse already exists, that's acceptable -- log it but
		// don't fail the whole operation.
		if _, ok := err.(*apperror.AppError); ok {
			// Conflict means reverse already exists; silently continue.
		} else {
			// The forward row is already written, so it is still announced.
			database.AfterCommit(ctx, func() { s.publish(RelationEventCreated, forward) })
			return nil, fmt.Errorf("creating reverse relation: %w", err)
		}
	} else {
		database.AfterCommit(ctx, func() { s.publish(RelationEventCreated, reverse) })
	}

	if err := s.notifyListing(ctx, forward); err != nil {
		return nil, err
	}
	database.AfterCommit(ctx, func() { s.publish(RelationEventCreated, forward) })
	return forward, nil
}

// ListByEntity returns all relations originating from the given entity.
func (s *relationService) ListByEntity(ctx context.Context, campaignID, entityID string) ([]Relation, error) {
	return s.repo.ListByEntity(ctx, campaignID, entityID)
}

// Delete removes a relation and its reverse direction to maintain
// bi-directional consistency. If the reverse is not found (e.g., due to
// a prior incomplete deletion), that's acceptable -- only the forward
// deletion is required to succeed.
func (s *relationService) Delete(ctx context.Context, id int) error {
	// Look up the relation to find the reverse direction.
	rel, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	// Find and delete the reverse relation first.
	// The reverse has: source=rel.Target, target=rel.Source, type=rel.ReverseRelationType.
	reverse, err := s.repo.FindReverse(ctx, rel.TargetEntityID, rel.SourceEntityID, rel.ReverseRelationType)
	if err != nil {
		return fmt.Errorf("finding reverse relation: %w", err)
	}
	if reverse != nil {
		if err := s.repo.Delete(ctx, reverse.ID); err != nil {
			// Log but don't fail — forward deletion is the primary operation.
			slog.Warn("failed to delete reverse relation",
				slog.Int("reverse_id", reverse.ID),
				slog.Any("error", err),
			)
		} else {
			database.AfterCommit(ctx, func() { s.publish(RelationEventDeleted, reverse) })
		}
	}

	// Delete the forward relation.
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	database.AfterCommit(ctx, func() { s.publish(RelationEventDeleted, rel) })
	// The listing is gone either way; a failure to follow it is logged, not
	// turned into a failed removal.
	if err := s.notifyListing(ctx, rel); err != nil {
		slog.Error("shop listing removed but its page was not updated", slog.Int("relation_id", id), slog.Any("error", err))
	}
	return nil
}

// GetByID retrieves a single relation by its primary key.
func (s *relationService) GetByID(ctx context.Context, id int) (*Relation, error) {
	return s.repo.FindByID(ctx, id)
}

// GetCommonTypes returns the predefined relation type pairs.
func (s *relationService) GetCommonTypes() []RelationTypePair {
	return CommonRelationTypes
}

// objectMetadata unwraps an object a client encoded twice and refuses any
// other string, which no reader of the column understands.
func objectMetadata(raw json.RawMessage) (json.RawMessage, error) {
	out := json.RawMessage(relmeta.Unwrap(raw))
	if relmeta.IsText(out) {
		return nil, apperror.NewBadRequest("metadata must be an object, not text")
	}
	return out, nil
}

// UpdateMetadata updates the metadata JSON for a relation.
func (s *relationService) UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error {
	metadata, err := objectMetadata(metadata)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateMetadata(ctx, id, metadata); err != nil {
		return err
	}
	s.publishByID(ctx, RelationEventMetadataUpdated, id)
	return nil
}

// mergeAttempts bounds the retries when a purchase or another edit lands
// between a merge's read and its write.
const mergeAttempts = 5

// MergeMetadata applies changes to the stored metadata object, writing only
// while it is still what was read.
func (s *relationService) MergeMetadata(ctx context.Context, id int, changes map[string]json.RawMessage) error {
	for range mergeAttempts {
		rel, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return err
		}
		fields := map[string]json.RawMessage{}
		if len(rel.Metadata) > 0 {
			if err := json.Unmarshal(relmeta.Unwrap(rel.Metadata), &fields); err != nil {
				return apperror.NewBadRequest("this item's stored details are not readable")
			}
			if fields == nil { // a stored "null"
				fields = map[string]json.RawMessage{}
			}
		}
		for k, v := range changes {
			if string(v) == "null" {
				delete(fields, k)
				continue
			}
			fields[k] = v
		}
		next, err := json.Marshal(fields)
		if err != nil {
			return apperror.NewBadRequest("invalid metadata")
		}
		// The database reports an unchanged row as not written.
		if bytes.Equal(next, rel.Metadata) {
			return nil
		}
		ok, err := s.UpdateMetadataIf(ctx, id, rel.Metadata, next)
		if err != nil || ok {
			return err
		}
	}
	return apperror.NewConflict("this item is busy; try the change again")
}

// UpdateMetadataIf updates the metadata only while it still equals expected.
func (s *relationService) UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error) {
	ok, err := s.repo.UpdateMetadataIf(ctx, id, expected, metadata)
	if err == nil && ok {
		s.publishByID(ctx, RelationEventMetadataUpdated, id)
	}
	return ok, err
}

// GetGraphData builds the relations graph for a campaign by fetching all
// relations and deduplicating entities into a node set.
func (s *relationService) GetGraphData(ctx context.Context, campaignID string, includeDmOnly bool) (*GraphData, error) {
	rels, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing campaign relations: %w", err)
	}
	return graphOf(rels, includeDmOnly), nil
}

// graphOf draws relations as a graph.
func graphOf(rels []GraphRelation, includeDmOnly bool) *GraphData {
	nodeMap := make(map[string]GraphNode)
	var edges []GraphEdge

	for _, r := range rels {
		// Skip dm_only relations for non-DM users.
		if r.DmOnly && !includeDmOnly {
			continue
		}
		// Add source node if not seen.
		if _, ok := nodeMap[r.SourceEntityID]; !ok {
			nodeMap[r.SourceEntityID] = GraphNode{
				ID:    r.SourceEntityID,
				Name:  r.SourceEntityName,
				Icon:  r.SourceEntityIcon,
				Color: r.SourceEntityColor,
				Slug:  r.SourceEntitySlug,
				Type:  r.SourceEntityType,
			}
		}
		// Add target node if not seen.
		if _, ok := nodeMap[r.TargetEntityID]; !ok {
			nodeMap[r.TargetEntityID] = GraphNode{
				ID:    r.TargetEntityID,
				Name:  r.TargetEntityName,
				Icon:  r.TargetEntityIcon,
				Color: r.TargetEntityColor,
				Slug:  r.TargetEntitySlug,
				Type:  r.TargetEntityType,
			}
		}

		edges = append(edges, GraphEdge{
			Source: r.SourceEntityID,
			Target: r.TargetEntityID,
			Type:   r.RelationType,
			Kind:   "relation",
		})
	}

	nodes := make([]GraphNode, 0, len(nodeMap))
	for _, n := range nodeMap {
		nodes = append(nodes, n)
	}

	if edges == nil {
		edges = []GraphEdge{}
	}

	return &GraphData{Nodes: nodes, Edges: edges}
}

// SetMentionLinkProvider injects the provider for @mention link data.
func (s *relationService) SetMentionLinkProvider(p MentionLinkProvider) {
	s.mentionProvider = p
}

// SetEntityViewFilter injects the entity-visibility filter used to hide
// private-entity nodes/edges from viewers who cannot see them.
func (s *relationService) SetEntityViewFilter(f EntityViewFilter) {
	s.entityViewFilter = f
}

// GetFilteredGraphData builds graph data with optional mention edges, type/search
// filtering, BFS local graph, and orphan detection.
func (s *relationService) GetFilteredGraphData(ctx context.Context, campaignID string, filter GraphFilter, includeDmOnly bool, viewerRole int, userID string) (*GraphData, error) {
	// Start with the base relation graph data.
	rels, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing campaign relations: %w", err)
	}
	if !includeDmOnly {
		rels, err = withoutKept(ctx, s.entityViewFilter, campaignID, userID, rels, graphItemHolder)
		if err != nil {
			return nil, fmt.Errorf("leaving out kept items: %w", err)
		}
	}
	data := graphOf(rels, includeDmOnly)

	// Merge @mention edges if requested and provider is available.
	if filter.IncludeMentions && s.mentionProvider != nil {
		mentions, mentionNodes, err := s.mentionProvider.GetMentionLinksForGraph(ctx, campaignID, includeDmOnly, userID)
		if err != nil {
			return nil, fmt.Errorf("getting mention links: %w", err)
		}

		// Build a node lookup from existing graph nodes.
		nodeMap := make(map[string]GraphNode, len(data.Nodes))
		for _, n := range data.Nodes {
			nodeMap[n.ID] = n
		}

		// Dedup mention edges against existing relation edges.
		edgeSet := make(map[string]bool)
		for _, e := range data.Edges {
			// Use sorted pair key to avoid duplicating A→B vs B→A.
			key := e.Source + "|" + e.Target
			if e.Source > e.Target {
				key = e.Target + "|" + e.Source
			}
			edgeSet[key] = true
		}

		for _, m := range mentions {
			key := m.SourceEntityID + "|" + m.TargetEntityID
			if m.SourceEntityID > m.TargetEntityID {
				key = m.TargetEntityID + "|" + m.SourceEntityID
			}
			// Skip if this pair already has a relation edge.
			if edgeSet[key] {
				continue
			}

			// A page no relation brought in is drawn from what the provider
			// says of it. A link with an end it does not describe is left
			// out: a node with no name is a page the viewer cannot open.
			src, okSrc := mentionEnd(nodeMap, mentionNodes, m.SourceEntityID)
			dst, okDst := mentionEnd(nodeMap, mentionNodes, m.TargetEntityID)
			if !okSrc || !okDst {
				continue
			}
			edgeSet[key] = true
			nodeMap[src.ID] = src
			nodeMap[dst.ID] = dst

			data.Edges = append(data.Edges, GraphEdge{
				Source: m.SourceEntityID,
				Target: m.TargetEntityID,
				Type:   "mentioned in",
				Kind:   "mention",
			})
		}

		// Rebuild nodes from map.
		data.Nodes = make([]GraphNode, 0, len(nodeMap))
		for _, n := range nodeMap {
			data.Nodes = append(data.Nodes, n)
		}
	}

	// Entity-visibility filter: drop nodes the viewer cannot see — and every
	// edge touching them — so private entities don't leak as named nodes to
	// anonymous / non-privileged viewers. ListByCampaign applies no
	// per-viewer filter, so this is the only gate on relation-derived nodes.
	// (Mention-derived edges are already viewer-filtered at both ends by the
	// mention provider; this checks them a second time.) Owner / site-admin /
	// DM-granted viewers (includeDmOnly) keep the full picture.
	if !includeDmOnly {
		// Fail closed: without the visibility filter a non-privileged viewer
		// would receive private-entity nodes. A nil filter is a wiring bug, not
		// a licence to serve the unfiltered graph.
		if s.entityViewFilter == nil {
			return nil, fmt.Errorf("relations: entity view filter not configured")
		}
		if err := s.filterGraphByVisibility(ctx, data, campaignID, viewerRole, userID); err != nil {
			return nil, err
		}
	}

	// Apply type filter: keep only nodes matching the requested types.
	if len(filter.Types) > 0 {
		typeSet := make(map[string]bool, len(filter.Types))
		for _, t := range filter.Types {
			typeSet[strings.ToLower(t)] = true
		}

		allowedNodes := make(map[string]bool)
		var filtered []GraphNode
		for _, n := range data.Nodes {
			if typeSet[strings.ToLower(n.Type)] {
				filtered = append(filtered, n)
				allowedNodes[n.ID] = true
			}
		}
		data.Nodes = filtered

		// Remove edges that reference removed nodes.
		var filteredEdges []GraphEdge
		for _, e := range data.Edges {
			if allowedNodes[e.Source] && allowedNodes[e.Target] {
				filteredEdges = append(filteredEdges, e)
			}
		}
		data.Edges = filteredEdges
	}

	// Apply search filter: keep only nodes whose name matches (case-insensitive).
	if filter.Search != "" {
		search := strings.ToLower(filter.Search)
		allowedNodes := make(map[string]bool)
		var filtered []GraphNode
		for _, n := range data.Nodes {
			if strings.Contains(strings.ToLower(n.Name), search) {
				filtered = append(filtered, n)
				allowedNodes[n.ID] = true
			}
		}
		data.Nodes = filtered

		var filteredEdges []GraphEdge
		for _, e := range data.Edges {
			if allowedNodes[e.Source] && allowedNodes[e.Target] {
				filteredEdges = append(filteredEdges, e)
			}
		}
		data.Edges = filteredEdges
	}

	// Apply BFS local graph if a focus entity is specified.
	if filter.FocusEntityID != "" {
		hops := filter.Hops
		if hops <= 0 {
			hops = 2
		}
		data = bfsSubgraph(data, filter.FocusEntityID, hops)
	}

	// Ensure non-nil slices for JSON serialization.
	if data.Nodes == nil {
		data.Nodes = []GraphNode{}
	}
	if data.Edges == nil {
		data.Edges = []GraphEdge{}
	}

	return data, nil
}

// mentionEnd returns the node for one end of a mention link: the one a
// relation already brought in, or the provider's. A node needs its page's id
// and name to count.
func mentionEnd(have, described map[string]GraphNode, id string) (GraphNode, bool) {
	if n, ok := have[id]; ok {
		return n, true
	}
	n, ok := described[id]
	if !ok || n.ID != id || n.Name == "" {
		return GraphNode{}, false
	}
	return n, true
}

// filterGraphByVisibility mutates data in place, removing every node the viewer
// (viewerRole + userID) cannot see and every edge that touches a removed node.
// Uses one batched visibility query for all node IDs (no per-node N+1).
func (s *relationService) filterGraphByVisibility(ctx context.Context, data *GraphData, campaignID string, viewerRole int, userID string) error {
	if len(data.Nodes) == 0 {
		return nil
	}

	ids := make([]string, 0, len(data.Nodes))
	for _, n := range data.Nodes {
		ids = append(ids, n.ID)
	}

	viewable, err := s.entityViewFilter.FilterViewableEntityIDs(ctx, campaignID, ids, viewerRole, userID)
	if err != nil {
		return fmt.Errorf("filtering graph nodes by visibility: %w", err)
	}

	filteredNodes := make([]GraphNode, 0, len(data.Nodes))
	for _, n := range data.Nodes {
		if viewable[n.ID] {
			filteredNodes = append(filteredNodes, n)
		}
	}
	data.Nodes = filteredNodes

	filteredEdges := make([]GraphEdge, 0, len(data.Edges))
	for _, e := range data.Edges {
		if viewable[e.Source] && viewable[e.Target] {
			filteredEdges = append(filteredEdges, e)
		}
	}
	data.Edges = filteredEdges
	return nil
}

// bfsSubgraph returns the subgraph reachable within maxHops from the focus
// entity. Uses breadth-first search treating all edges as undirected.
func bfsSubgraph(data *GraphData, focusID string, maxHops int) *GraphData {
	// Build adjacency list.
	adj := make(map[string][]string)
	for _, e := range data.Edges {
		adj[e.Source] = append(adj[e.Source], e.Target)
		adj[e.Target] = append(adj[e.Target], e.Source)
	}

	// BFS from focus.
	visited := map[string]int{focusID: 0}
	queue := []string{focusID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		depth := visited[current]
		if depth >= maxHops {
			continue
		}
		for _, neighbor := range adj[current] {
			if _, seen := visited[neighbor]; !seen {
				visited[neighbor] = depth + 1
				queue = append(queue, neighbor)
			}
		}
	}

	// Build node lookup for filtering.
	nodeMap := make(map[string]GraphNode, len(data.Nodes))
	for _, n := range data.Nodes {
		nodeMap[n.ID] = n
	}

	// Collect reachable nodes.
	nodes := make([]GraphNode, 0, len(visited))
	for id := range visited {
		if n, ok := nodeMap[id]; ok {
			nodes = append(nodes, n)
		}
	}

	// Collect edges where both endpoints are reachable.
	var edges []GraphEdge
	for _, e := range data.Edges {
		if _, srcOk := visited[e.Source]; srcOk {
			if _, tgtOk := visited[e.Target]; tgtOk {
				edges = append(edges, e)
			}
		}
	}
	if edges == nil {
		edges = []GraphEdge{}
	}

	return &GraphData{Nodes: nodes, Edges: edges}
}
