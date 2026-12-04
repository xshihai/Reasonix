package pluginpkg

import (
	"os"
	"path/filepath"
	"testing"
)

// The TAPD board kit in examples/ is the worked example of a page plugin: it
// must parse as a real package and its page must be a file that exists, or the
// example teaches a shape the host would refuse.
func TestTheTapdBoardKitIsALegalPackage(t *testing.T) {
	root := filepath.Join("..", "..", "..", "examples", "tapd-board-kit")
	pkg, _, err := ParseDir(root)
	if err != nil {
		t.Fatalf("ParseDir(%s): %v", root, err)
	}
	if pkg.Manifest.Name != "tapd-board" {
		t.Fatalf("name = %q", pkg.Manifest.Name)
	}
	var page *UISurface
	for _, s := range pkg.Manifest.Runtime.Surfaces() {
		if s.ID == "board" {
			surface := s
			page = &surface
		}
	}
	if page == nil {
		t.Fatal("the kit declares no board surface")
	}
	if page.Placement != PlacementWorkbench || page.Render != RenderWeb || page.Entry != "web/index.html" {
		t.Fatalf("board surface = %+v", page)
	}
	if !pkg.Manifest.Runtime.HasWebSurface() {
		t.Fatal("HasWebSurface = false")
	}
	if len(pkg.Manifest.Runtime.RPC) != 1 || pkg.Manifest.Runtime.RPC[0] != "tapd.stories" {
		t.Fatalf("rpc = %v, want the one method the page calls", pkg.Manifest.Runtime.RPC)
	}
	for _, rel := range []string{page.Entry, "web/page.js", "web/page.css"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("page asset %s: %v", rel, err)
		}
	}
}
