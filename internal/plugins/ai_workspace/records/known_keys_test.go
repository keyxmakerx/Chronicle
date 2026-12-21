package records

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// sourceStrings walks the package's own source, joining literal concatenations.
func sourceFiles(t *testing.T) map[string]*ast.File {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*ast.File{}
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") || n == "known_keys.go" {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = f
	}
	return files
}

func literal(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		return constant.StringVal(constant.MakeFromLiteral(v.Value, v.Kind, 0)), true
	case *ast.BinaryExpr:
		a, ok1 := literal(v.X)
		b, ok2 := literal(v.Y)
		return a + b, ok1 && ok2
	}
	return "", false
}

var fencedBlock = regexp.MustCompile("(?s)```\n---\n(.*?)\n---\n")

// Every block the how-to-write text shows must raise no unknown-key warning,
// and so must every key a kind reads by name.
func TestKnownKeys(t *testing.T) {
	files := sourceFiles(t)
	shown := map[string]bool{}
	named := map[string]bool{}
	read := map[string]bool{}
	for name, f := range files {
		// These read something else than a block of their own kind's keys.
		top := !strings.HasPrefix(name, "lookup") && name != "system_entry.go" &&
			name != "design_gallery.go" && name != "features.go"
		ast.Inspect(f, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == "Name" && fn.Recv != nil && len(fn.Body.List) == 1 {
				if ret, ok := fn.Body.List[0].(*ast.ReturnStmt); ok {
					if s, ok := literal(ret.Results[0]); ok {
						named[s] = true
					}
				}
			}
			if call, ok := n.(*ast.CallExpr); ok && top && len(call.Args) == 1 {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "Str", "Has", "Int", "Float", "Bool", "List", "Date":
						if s, ok := literal(call.Args[0]); ok {
							read[s] = true
						}
					}
				}
			}
			if ix, ok := n.(*ast.IndexExpr); ok && top {
				if sel, ok := ix.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Fields" {
					if s, ok := literal(ix.Index); ok {
						read[s] = true
					}
				}
			}
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			s, ok := literal(e)
			if !ok {
				return true
			}
			for _, m := range fencedBlock.FindAllStringSubmatch(s, -1) {
				if strings.Contains(m[1], "%") {
					continue // a template filled at run time
				}
				var fields map[string]any
				if err := yaml.Unmarshal([]byte(m[1]), &fields); err != nil {
					t.Errorf("example does not parse: %v\n%s", err, m[1])
					continue
				}
				kind, _ := fields["kind"].(string)
				if _, listed := kindKeys[kind]; !listed {
					continue
				}
				shown[kind] = true
				if w := keyWarnings(kind, Record{Kind: kind, Fields: fields}); len(w) > 0 {
					t.Errorf("%s example warns: %v", kind, w)
				}
			}
			return false
		})
	}
	for kind := range named {
		if _, listed := kindKeys[kind]; !listed && kind != "system-entry" {
			t.Errorf("kind %s has no entry in kindKeys", kind)
		}
	}
	for kind := range kindKeys {
		if !shown[kind] {
			t.Errorf("no example checked for kind %s", kind)
		}
	}
	all := map[string]bool{"kind": true, "action": true, "name": true, "reason": true}
	for _, keys := range kindKeys {
		for _, k := range keys {
			all[k] = true
		}
	}
	// Keys read from the entries of a list, not from the block itself.
	for _, k := range []string{"gives", "event_tag", "is", "op", "tracker", "days", "time"} {
		all[k] = true
	}
	for k := range read {
		if !all[strings.ToLower(k)] {
			t.Errorf("key %s is read but listed under no kind", strconv.Quote(k))
		}
	}
}

func TestPlanWarnsOnUnknownKey(t *testing.T) {
	_, p := NewRegistry(TagKind{}).Plan(t.Context(), "c", Actor{}, Record{
		Kind: "tag", Action: ActionCreate, Name: "Ally",
		Fields: map[string]any{"kind": "tag", "name": "Ally", "colr": "red"},
	})
	want := "`colr` is not a key of the tag block, so it was ignored"
	if !strings.Contains(strings.Join(p.Warnings, "\n"), want) {
		t.Errorf("warnings = %v, want %q", p.Warnings, want)
	}
}
