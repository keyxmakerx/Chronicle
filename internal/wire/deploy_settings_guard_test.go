package wire

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// imageOwnedEnv are variables the image sets itself. Compose must not list
// them bare: a bare name that is unset outside removes the image's value.
var imageOwnedEnv = map[string]bool{"CHRONICLE_VERSION": true}

// notPassedEnv are variables compose must never pass on. DATABASE_URL replaces
// the DB_* values, and older .env files carry one pointing at localhost, which
// inside the container is not the database.
var notPassedEnv = map[string]bool{"DATABASE_URL": true}

// TestComposeAndDocsCoverEverySetting fails when the server reads a variable
// that docker-compose.yml does not pass to the container or that the
// deployment guide does not describe: setting it would silently do nothing.
func TestComposeAndDocsCoverEverySetting(t *testing.T) {
	root := filepath.Join("..", "..")
	read := envReadByServer(t, root)

	var compose struct {
		Services map[string]struct {
			Environment []string `yaml:"environment"`
		} `yaml:"services"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &compose); err != nil {
		t.Fatalf("docker-compose.yml: %v", err)
	}
	passed := map[string]bool{}
	for _, entry := range compose.Services["chronicle"].Environment {
		name, _, hasValue := strings.Cut(entry, "=")
		passed[name] = true
		if notPassedEnv[name] {
			t.Errorf("%s must not be passed to the container", name)
		}
		if !hasValue && imageOwnedEnv[name] {
			t.Errorf("%s is listed bare, which removes the value the image sets", name)
		}
	}

	docs, err := os.ReadFile(filepath.Join(root, "docs", "deployment.md"))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range read {
		if !passed[name] && !imageOwnedEnv[name] && !notPassedEnv[name] {
			t.Errorf("%s is read by the server but not passed by docker-compose.yml", name)
		}
		if !strings.Contains(string(docs), "`"+name+"`") {
			t.Errorf("%s is read by the server but not in docs/deployment.md", name)
		}
	}
}

// envReadByServer lists every variable named in a call to os.Getenv,
// os.LookupEnv or a getEnv helper in the server's own code.
func envReadByServer(t *testing.T, root string) []string {
	t.Helper()
	found := map[string]bool{}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// dbtest is test support and never part of the server.
			if d.IsDir() {
				if d.Name() == "dbtest" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				fn := ""
				switch f := call.Fun.(type) {
				case *ast.Ident:
					fn = f.Name
				case *ast.SelectorExpr:
					if pkg, ok := f.X.(*ast.Ident); ok && pkg.Name == "os" {
						fn = f.Sel.Name
					}
				}
				if fn != "Getenv" && fn != "LookupEnv" && !strings.HasPrefix(fn, "getEnv") {
					return true
				}
				if lit, ok := call.Args[0].(*ast.BasicLit); ok {
					name, err := strconv.Unquote(lit.Value)
					if err == nil {
						found[name] = true
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !found["SECRET_KEY"] || !found["BOOT_FAIL_BACKOFF"] {
		t.Fatalf("the scan no longer finds known settings: %v", found)
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
