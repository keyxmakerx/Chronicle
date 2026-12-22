package systems

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const manifestSchemaPath = "../../docs/repo-templates/chronicle-systems/schema/manifest.schema.json"

// The published schema refuses keys it does not name, so a key the loader
// reads and the schema lacks makes a package author's valid manifest fail
// their editor's check. Every key goes in both.
func TestManifestSchemaNamesEveryKey(t *testing.T) {
	raw, err := os.ReadFile(manifestSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	c := schemaCompare{t: t, root: root}
	c.compare(reflect.TypeOf(SystemManifest{}), root, "manifest", 0)
	// Read from raw JSON, so the walk above stops at it.
	props, _ := root["properties"].(map[string]any)
	c.compare(reflect.TypeOf([]CompanionFollowRule{}), props["companion_follows_hero"], "companion_follows_hero", 0)
}

// notRead are the keys the schema takes though the loader ignores them: a
// package may keep them for its own use.
var notRead = map[string]bool{"manifest.widgets[].config": true}

type schemaCompare struct {
	t    *testing.T
	root map[string]any
}

// resolve follows a node's $ref into the schema's $defs.
func (c schemaCompare) resolve(node any) map[string]any {
	n, _ := node.(map[string]any)
	for ref, ok := n["$ref"].(string); ok; ref, ok = n["$ref"].(string) {
		defs, _ := c.root["$defs"].(map[string]any)
		n, _ = defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		if n == nil {
			c.t.Errorf("%s names no definition", ref)
		}
	}
	return n
}

func (c schemaCompare) compare(typ reflect.Type, node any, path string, depth int) {
	n := c.resolve(node)
	if n == nil || depth > 12 {
		return
	}
	switch typ.Kind() {
	case reflect.Pointer:
		c.compare(typ.Elem(), n, path, depth)
	case reflect.Slice:
		c.compare(typ.Elem(), n["items"], path+"[]", depth+1)
	case reflect.Map:
		c.compare(typ.Elem(), n["additionalProperties"], path+".*", depth+1)
	case reflect.Struct:
		props, _ := n["properties"].(map[string]any)
		if props == nil {
			c.t.Errorf("%s: the schema does not say which keys it takes", path)
			return
		}
		read := map[string]bool{}
		c.fields(typ, props, read, path, depth)
		for key := range props {
			if !read[key] && !notRead[path+"."+key] {
				c.t.Errorf("%s: the schema names %q, which the loader does not read", path, key)
			}
		}
	}
}

func (c schemaCompare) fields(typ reflect.Type, props map[string]any, read map[string]bool, path string, depth int) {
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Anonymous && f.Tag.Get("json") == "" {
			c.fields(f.Type, props, read, path, depth)
			continue
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if key == "" || key == "-" {
			continue
		}
		read[key] = true
		sub, ok := props[key]
		if !ok {
			c.t.Errorf("%s: the loader reads %q, which the schema lacks", path, key)
			continue
		}
		c.compare(f.Type, sub, path+"."+key, depth+1)
	}
}
