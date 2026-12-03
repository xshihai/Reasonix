package update

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestStudioCatalogNamesTheStudioLine(t *testing.T) {
	if StudioCatalog == "" {
		t.Fatal("StudioCatalog is empty, so every Options built from it fails at fetch")
	}
	if !strings.Contains(StudioCatalog, "/"+catalogTag+"/") {
		t.Fatalf("StudioCatalog does not name the catalog release (%q); its entries would name another product's artifacts", StudioCatalog)
	}
	if !strings.HasPrefix(StudioCatalog, githubDownloadBase+"/") {
		t.Fatalf("StudioCatalog = %q, want a file on this repository's own releases", StudioCatalog)
	}
}

// A release listed by one catalog cannot be installed from another, and an
// Options that omits IndexURL fails only once a user asks for an update. The
// guard reads this package's own source; desktop/next and appupdate hold the
// same guard over the literals written there. This package builds none itself
// any more — the hub reads the release list directly.
func TestEveryOptionsLiteralSetsIndexURL(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		// Every file, whatever its build tags: an Options behind a tag reads the
		// wrong catalog just as surely as one in the default build.
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if id, ok := lit.Type.(*ast.Ident); !ok || id.Name != "Options" {
				return true
			}
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "IndexURL" {
					return true
				}
			}
			t.Errorf("%s: Options does not set IndexURL, so its fetch has no catalog to read", fset.Position(lit.Pos()))
			return true
		})
	}
}

// The hub reads the release list of this repository, so what it offers is what
// the project publishes: a list assembled anywhere else would offer to update
// Studio into a different product.
func TestHubReadsTheProjectReleaseList(t *testing.T) {
	const prefix = "https://api.github.com/repos/"
	if !strings.HasPrefix(GitHubReleasesURL, prefix+GitHubRepo+"/") {
		t.Fatalf("GitHubReleasesURL = %q, want the %s repository", GitHubReleasesURL, GitHubRepo)
	}
}
