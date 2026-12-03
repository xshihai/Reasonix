package pluginpkg

import (
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
)

// v2WithRuntime writes a v2 package around one runtime block and parses it.
func v2WithRuntime(t *testing.T, runtime string) (Package, []string, error) {
	t.Helper()
	root := testenv.TempDir(t)
	writeV2Plugin(t, root, `{
  "apiVersion": "reasonix.io/plugin/v2",
  "name": "pm-tapd",
  "version": "0.3.0",
  "runtime": `+runtime+`
}`)
	writeTestFile(t, filepath.Join(root, "web", "index.html"), "<!doctype html><title>board</title>")
	return ParseDir(root)
}

func TestManifestV2AcceptsAWorkbenchPage(t *testing.T) {
	pkg, warnings, err := v2WithRuntime(t, `{
    "command": "./bin/pm",
    "capabilities": ["ui", "secrets", "tools"],
    "rpc": ["tasks.list", "tasks.get", "tasks.comment.add"],
    "ui": { "surfaces": [
      { "id": "board", "title": "TAPD board", "placement": "workbench", "render": "web", "entry": "web/index.html" },
      { "id": "summary", "title": "My work" }
    ] }
  }`)
	if err != nil {
		t.Fatalf("ParseDir: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	surfaces := pkg.Manifest.Runtime.Surfaces()
	if len(surfaces) != 2 {
		t.Fatalf("surfaces = %d, want 2", len(surfaces))
	}
	if surfaces[0].Entry != "web/index.html" || surfaces[0].Render != RenderWeb {
		t.Fatalf("page surface = %+v", surfaces[0])
	}
	// A surface that names no placement or renderer needs no ceremony: it is a
	// rail summary drawn by host components.
	if surfaces[1].Placement != PlacementRail || surfaces[1].Render != RenderDeclarative {
		t.Fatalf("defaulted surface = %+v", surfaces[1])
	}
	if len(pkg.Manifest.Runtime.RPC) != 3 {
		t.Fatalf("rpc = %v", pkg.Manifest.Runtime.RPC)
	}
	if !pkg.Manifest.Runtime.HasWebSurface() {
		t.Fatal("HasWebSurface = false, want true")
	}
}

func TestManifestV2RefusesSurfacesStudioCannotMount(t *testing.T) {
	cases := []struct {
		name    string
		runtime string
		want    string
	}{
		{
			name:    "declarative in the workbench",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","placement":"workbench","render":"declarative"}]}}`,
			want:    "takes web pages only",
		},
		{
			name:    "page outside the workbench",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","placement":"rail","render":"web","entry":"web/index.html"}]}}`,
			want:    "only allowed at placement",
		},
		{
			name:    "page without an entry",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","placement":"workbench","render":"web"}]}}`,
			want:    "entry is required",
		},
		{
			name:    "entry escaping the root",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","placement":"workbench","render":"web","entry":"../elsewhere/index.html"}]}}`,
			want:    "escapes the plugin root",
		},
		{
			name:    "declarative surface carrying an entry",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","entry":"web/index.html"}]}}`,
			want:    "only valid for render",
		},
		{
			name:    "duplicate ids",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B"},{"id":"b","title":"B again"}]}}`,
			want:    "declared twice",
		},
		{
			name:    "unknown placement",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","placement":"sidebar"}]}}`,
			want:    "unknown placement",
		},
		{
			name:    "unknown renderer",
			runtime: `{"command":"./x","capabilities":["ui"],"ui":{"surfaces":[{"id":"b","title":"B","render":"iframe"}]}}`,
			want:    "unknown renderer",
		},
		{
			name:    "surface without the ui capability",
			runtime: `{"command":"./x","ui":{"surfaces":[{"id":"b","title":"B"}]}}`,
			want:    `runtime.ui needs "ui"`,
		},
		{
			name:    "rpc without the ui capability",
			runtime: `{"command":"./x","rpc":["tasks.list"]}`,
			want:    `runtime.rpc needs "ui"`,
		},
		{
			name:    "rpc name with a space",
			runtime: `{"command":"./x","capabilities":["ui"],"rpc":["tasks list"]}`,
			want:    "dotted lowercase method name",
		},
		{
			name:    "rpc name with a capital",
			runtime: `{"command":"./x","capabilities":["ui"],"rpc":["Tasks.list"]}`,
			want:    "dotted lowercase method name",
		},
		{
			name:    "rpc listed twice",
			runtime: `{"command":"./x","capabilities":["ui"],"rpc":["tasks.list","tasks.list"]}`,
			want:    "listed twice",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := v2WithRuntime(t, tc.runtime)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestManifestV2WarnsAboutAMissingPageRatherThanRefusing(t *testing.T) {
	root := testenv.TempDir(t)
	writeV2Plugin(t, root, `{
  "apiVersion": "reasonix.io/plugin/v2",
  "name": "pm-tapd",
  "runtime": {
    "command": "./bin/pm",
    "capabilities": ["ui"],
    "ui": { "surfaces": [{ "id": "board", "title": "Board", "placement": "workbench", "render": "web", "entry": "web/missing.html" }] }
  }
}`)
	pkg, warnings, err := ParseDir(root)
	if err != nil {
		t.Fatalf("ParseDir: %v", err)
	}
	if pkg.Manifest.Runtime == nil {
		t.Fatal("runtime was dropped")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `surface "board" entry "web/missing.html" does not exist`) {
		t.Fatalf("warnings = %v, want one missing entry", warnings)
	}
}

func TestRuntimeTrustTextNamesSurfacesAndTheNetworkPolicy(t *testing.T) {
	rt := &RuntimeSpec{
		Command:      "./bin/pm",
		Capabilities: []string{"ui", "secrets"},
		RPC:          []string{"tasks.list", "auth.status"},
		UI: &RuntimeUI{Surfaces: []UISurface{
			{ID: "board", Title: "TAPD board", Placement: PlacementWorkbench, Render: RenderWeb, Entry: "web/index.html"},
			{ID: "summary", Title: "My work", Placement: PlacementRail, Render: RenderDeclarative},
		}},
	}
	text := RuntimeTrustText(rt)
	for _, want := range []string{
		"capabilities: ui, secrets",
		"rpc: tasks.list, auth.status",
		"board [workbench/web] web/index.html - TAPD board",
		"summary [rail/declarative] - My work",
		"network: any",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("trust text missing %q:\n%s", want, text)
		}
	}
}

func TestRuntimeTrustTextOmitsTheNetworkLineWithoutAPage(t *testing.T) {
	rt := &RuntimeSpec{Command: "./x", Capabilities: []string{"ui"}, UI: &RuntimeUI{Surfaces: []UISurface{
		{ID: "summary", Title: "My work", Placement: PlacementRail, Render: RenderDeclarative},
	}}}
	if strings.Contains(RuntimeTrustText(rt), "network:") {
		t.Fatalf("declarative-only runtime printed a network policy:\n%s", RuntimeTrustText(rt))
	}
}
