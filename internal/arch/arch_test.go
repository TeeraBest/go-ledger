// Package arch enforces the dependency rules of the layered design in CI.
// Dependencies point inward: the domain (ledger) imports nothing from this
// module, and every other layer may import only the layers inside it.
package arch

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "github.com/TeeraBest/go-ledger/"

// allowed maps each checked package directory (relative to the repo root) to
// the module-internal packages it may import. Anything not listed, such as
// cmd/server, is the composition root and is not checked.
var allowed = map[string][]string{
	"internal/ledger":       {},                  // domain: no internal imports
	"internal/outbox":       {"internal/ledger"}, // application: uses domain types only
	"internal/httpapi":      {"internal/ledger"}, // interface adapter: uses domain types only
	"internal/store/memory": {"internal/ledger"}, // infrastructure adapter: implements the domain port
}

func TestInwardOnlyDependencies(t *testing.T) {
	root := filepath.Join("..", "..")
	for dir, deps := range allowed {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("%s: no Go files found, update the arch rules", dir)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue // tests may use fixtures from other layers
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range parsed.Imports {
				path, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(path, modulePrefix) {
					if isThirdParty(path) {
						t.Errorf("%s imports %q: the module is standard-library only", f, path)
					}
					continue
				}
				internal := strings.TrimPrefix(path, modulePrefix)
				if !slices.Contains(deps, internal) {
					t.Errorf("%s imports %q: %s may not depend on %s", f, path, dir, internal)
				}
			}
		}
	}
}

// isThirdParty reports whether an import path is outside the standard library.
// Standard-library paths have no dot in their first element.
func isThirdParty(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".")
}
