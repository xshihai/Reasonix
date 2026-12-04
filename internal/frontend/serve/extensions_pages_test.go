package serve

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"reasonix/internal/ext/extension/uihub"
	"reasonix/internal/session/control"
)

func responseBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestExtensionPagesAreListedAndOpenedOnDemand(t *testing.T) {
	ctl := &extensionCtl{pages: []control.ExtensionPageView{{
		PluginID: "tapd", SurfaceID: "board", Title: "TAPD", Entry: "web/index.html", Icon: "plug",
	}}}
	srv := extensionServer(t, ctl)

	resp, err := http.Get(srv.URL + "/extensions/pages")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /extensions/pages = %d", resp.StatusCode)
	}
	var pages []extensionPageEntry
	if err := json.NewDecoder(resp.Body).Decode(&pages); err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].PluginID != "tapd" || pages[0].SurfaceID != "board" || pages[0].Entry != "web/index.html" || pages[0].Icon != "plug" {
		t.Fatalf("catalog: %+v", pages)
	}

	resp = postJSON(t, srv.URL+"/extensions/pages/open", map[string]string{"pluginId": "tapd", "surfaceId": "board"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST open = %d: %s", resp.StatusCode, responseBody(t, resp))
	}
	if len(ctl.opened) != 1 || ctl.opened[0] != [2]string{"tapd", "board"} {
		t.Fatalf("controller saw %+v", ctl.opened)
	}

	resp = postJSON(t, srv.URL+"/extensions/pages/close", map[string]string{"pluginId": "tapd", "surfaceId": "board"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST close = %d: %s", resp.StatusCode, responseBody(t, resp))
	}
	if len(ctl.closed) != 1 || ctl.closed[0] != [2]string{"tapd", "board"} {
		t.Fatalf("controller saw %+v", ctl.closed)
	}
}

func TestExtensionPageRefusalsCarryTheirIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code string
		want int
	}{
		{"unknown", uihub.ErrPageUnknown, "extension.page_unknown", http.StatusNotFound},
		{"unavailable", uihub.ErrPageUnavailable, "extension.page_unavailable", http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctl := &extensionCtl{openErr: tc.err}
			srv := extensionServer(t, ctl)
			resp := postJSON(t, srv.URL+"/extensions/pages/open", map[string]string{"pluginId": "tapd", "surfaceId": "board"})
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tc.want, responseBody(t, resp))
			}
			var reason Reason
			if err := json.NewDecoder(resp.Body).Decode(&reason); err != nil {
				t.Fatal(err)
			}
			if reason.Code != tc.code {
				t.Fatalf("code = %q, want %q", reason.Code, tc.code)
			}
		})
	}
}

func TestExtensionPageNeedsBothIdentities(t *testing.T) {
	ctl := &extensionCtl{}
	srv := extensionServer(t, ctl)
	resp := postJSON(t, srv.URL+"/extensions/pages/open", map[string]string{"pluginId": "tapd"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", resp.StatusCode, responseBody(t, resp))
	}
	if len(ctl.opened) != 0 {
		t.Fatalf("partial identity reached the controller: %+v", ctl.opened)
	}
}
