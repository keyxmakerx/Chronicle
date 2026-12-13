// The dynamic widget-type registry. Widget types register their behavior
// here declaratively instead of being hardcoded into each block's renderer.
// The registry is the app-code guard for the widget_type namespace (a
// registered slug == a valid widget_type value), so a new widget type plugs
// in by registering, with no schema change.
package widgetbindings

import (
	"context"
	"errors"
	"sync"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// ErrNotImplemented is returned by P1 stubs (ListInstances/CreateInstance) that
// P4 (the create-or-pick UI) fills in.
var ErrNotImplemented = errors.New("widgetbindings: not implemented in this wave")

// InstanceRef is a lightweight instance summary for the picker.
type InstanceRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Icon  string `json:"icon,omitempty"`
	Color string `json:"color,omitempty"`
}

// CreateInput is the generic payload for WidgetType.CreateInstance. The
// binding HTTP handler collects form fields into it (so the handler stays
// widget-type-agnostic) and each WidgetType type-asserts it and reads what
// it needs; Raw carries any extra fields a type wants without changing this
// boundary.
type CreateInput struct {
	Name string
	Raw  map[string]string
}

// BlockRenderContext is the seam that lets the binding handler re-render a
// widget's entity block without importing the widget plugin: widget plugins
// depend on widgetbindings, so widgetbindings delegates rendering back
// through the registry via WidgetType.RenderBlock. The Resolution is
// pre-computed by the caller, so RenderBlock is a pure "render this
// resolved instance".
type BlockRenderContext struct {
	CC         *campaigns.CampaignContext
	HostID     string // the entity id (host)
	UserID     string // viewing user (player-visibility filtering)
	CSRFToken  string
	Role       int // the viewer's effective role (campaigns.Role as int)
	Resolution Resolution
	// OpenOnArrival asks the block to open its instance as soon as the page
	// loads, for a page that exists only to show it (a map handout).
	OpenOnArrival bool
}

// WidgetType declares one widget type's behavior to the framework. Owning
// plugins implement it and register an instance at startup; the binding
// Service drives resolution through it without importing the plugin.
type WidgetType interface {
	// Slug is the persisted widget_type discriminator (e.g. "calendar").
	Slug() string

	// InstanceExists reports whether instanceID is a real instance of this
	// widget type that belongs to campaignID. It is BOTH the orphan guard and
	// the campaign-scope security check (the instance fetch is the #1 leakage
	// vector) — it must return false for a missing OR cross-campaign instance.
	InstanceExists(ctx context.Context, campaignID, instanceID string) (bool, error)

	// DefaultInstance returns the unbound default instance for a host — i.e.
	// today's behavior (calendar → the campaign's default calendar). ok=false
	// when there is no default. MUST equal pre-framework behavior so unbound
	// hosts render identically (zero churn for #411–#420).
	DefaultInstance(ctx context.Context, host HostRef) (instanceID string, ok bool, err error)

	// ListInstances powers the P4 picker (campaign's instances of this type).
	ListInstances(ctx context.Context, campaignID string, role int) ([]InstanceRef, error)
	// CreateInstance powers the P4 "create new" flow.
	CreateInstance(ctx context.Context, campaignID string, input any) (instanceID string, err error)

	// RenderBlock re-renders this widget's entity block for the resolved
	// host, letting a bind/unbind return a swappable fragment instead of
	// forcing a full page reload. Wrap the output in BlockHost so the
	// rendered fragment carries the stable swap-target id.
	RenderBlock(ctx context.Context, rc BlockRenderContext) templ.Component
}

// Registry holds the registered widget types. Safe for concurrent reads after
// startup (writes happen during app wiring).
type Registry struct {
	mu    sync.RWMutex
	types map[string]WidgetType
}

// NewRegistry creates an empty widget-type registry.
func NewRegistry() *Registry {
	return &Registry{types: make(map[string]WidgetType)}
}

// Register adds (or replaces) a widget type by its slug.
func (r *Registry) Register(wt WidgetType) {
	if wt == nil || wt.Slug() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types[wt.Slug()] = wt
}

// Get returns the widget type for a slug.
func (r *Registry) Get(slug string) (WidgetType, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	wt, ok := r.types[slug]
	return wt, ok
}

// IsValidWidgetType reports whether slug names a registered widget type. This
// is the app-code namespace guard (no DB enum).
func (r *Registry) IsValidWidgetType(slug string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.types[slug]
	return ok
}

// Slugs returns the registered widget-type slugs (stable-ish; for diagnostics).
func (r *Registry) Slugs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.types))
	for s := range r.types {
		out = append(out, s)
	}
	return out
}

// viewerKey carries the member a picker listing is for.
type viewerKey struct{}

// WithViewer returns a context naming the member a ListInstances call is for,
// so a widget type can apply that member's own visibility rules and not only
// their role.
func WithViewer(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, viewerKey{}, userID)
}

// ViewerID is the member a ListInstances call is for. Empty means nobody is
// named, which a widget type must treat as the least-privileged viewer.
func ViewerID(ctx context.Context) string {
	id, _ := ctx.Value(viewerKey{}).(string)
	return id
}
