// extensions.go — the interactive half of an extension's UI surface.
package serve

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"reasonix/internal/ext/extension/uihub"
)

// Publications travel out on the event stream as extension_surface, so these
// three routes only carry what the user sends back: the action list a frontend
// offers, an invocation, and a published form's values.
func (s *Server) registerExtensionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /extensions/actions", s.extensionActions)
	mux.HandleFunc("GET /extensions/pages", s.extensionPages)
	mux.HandleFunc("GET /extensions/surfaces", s.extensionSurfaces)
	mux.HandleFunc("POST /extensions/pages/open", s.openExtensionPage)
	mux.HandleFunc("POST /extensions/pages/close", s.closeExtensionPage)
	mux.HandleFunc("POST /extensions/action", s.invokeExtensionAction)
	mux.HandleFunc("POST /extensions/submit", s.submitExtensionForm)
}

type extensionActionEntry struct {
	PluginID string `json:"pluginId"`
	ActionID string `json:"actionId"`
	Label    string `json:"label,omitempty"`
	Slash    string `json:"slash,omitempty"`
}

// No extension runtime means no actions, which is an empty list and not an
// error: a frontend renders the same empty affordance either way.
func (s *Server) extensionActions(w http.ResponseWriter, _ *http.Request) {
	actions := s.ctl().ExtensionActions()
	out := make([]extensionActionEntry, 0, len(actions))
	for _, a := range actions {
		out = append(out, extensionActionEntry{
			PluginID: a.PluginID,
			ActionID: a.ActionID,
			Label:    a.Label,
			Slash:    a.Slash,
		})
	}
	writeJSON(w, out)
}

type extensionPageEntry struct {
	PluginID  string `json:"pluginId"`
	SurfaceID string `json:"surfaceId"`
	Title     string `json:"title,omitempty"`
	Entry     string `json:"entry"`
	Icon      string `json:"icon,omitempty"`
}

// The catalog is installed state, not session state: a frontend can list the
// pages a user may open without any of them being open in this conversation.
func (s *Server) extensionPages(w http.ResponseWriter, _ *http.Request) {
	pages := s.ctl().ExtensionPages()
	out := make([]extensionPageEntry, 0, len(pages))
	for _, page := range pages {
		out = append(out, extensionPageEntry{
			PluginID: page.PluginID, SurfaceID: page.SurfaceID,
			Title: page.Title, Entry: page.Entry, Icon: page.Icon,
		})
	}
	writeJSON(w, out)
}

func extensionPageRequest(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	var req struct {
		PluginID  string `json:"pluginId"`
		SurfaceID string `json:"surfaceId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badBody(w)
		return "", "", false
	}
	pluginID, surfaceID := strings.TrimSpace(req.PluginID), strings.TrimSpace(req.SurfaceID)
	if pluginID == "" || surfaceID == "" {
		missingField(w, "pluginId and surfaceId")
		return "", "", false
	}
	return pluginID, surfaceID, true
}

func extensionPageFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, uihub.ErrPageUnknown):
		refuse(w, http.StatusNotFound, "extension.page_unknown", err.Error(), nil)
	case errors.Is(err, uihub.ErrPageUnavailable):
		refuse(w, http.StatusConflict, "extension.page_unavailable", err.Error(), nil)
	default:
		saveFailed(w, http.StatusUnprocessableEntity, "extension.page_failed", err)
	}
}

func (s *Server) openExtensionPage(w http.ResponseWriter, r *http.Request) {
	pluginID, surfaceID, ok := extensionPageRequest(w, r)
	if !ok {
		return
	}
	if err := s.ctl().OpenExtensionPage(pluginID, surfaceID); err != nil {
		extensionPageFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) closeExtensionPage(w http.ResponseWriter, r *http.Request) {
	pluginID, surfaceID, ok := extensionPageRequest(w, r)
	if !ok {
		return
	}
	if err := s.ctl().CloseExtensionPage(pluginID, surfaceID); err != nil {
		extensionPageFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) invokeExtensionAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string            `json:"name"`
		Args map[string]string `json:"args"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badBody(w)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		missingField(w, "name")
		return
	}
	// The extension owns the outcome: a declined action is its answer, not a
	// server fault, and its message is already credential-redacted by the hub.
	message, err := s.ctl().InvokeExtensionAction(r.Context(), name, req.Args)
	if err != nil {
		saveFailed(w, http.StatusUnprocessableEntity, "extension.action_failed", err)
		return
	}
	writeJSON(w, map[string]string{"message": message})
}

func (s *Server) submitExtensionForm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PluginID  string         `json:"pluginId"`
		SurfaceID string         `json:"surfaceId"`
		Values    map[string]any `json:"values"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badBody(w)
		return
	}
	pluginID := strings.TrimSpace(req.PluginID)
	surfaceID := strings.TrimSpace(req.SurfaceID)
	if pluginID == "" || surfaceID == "" {
		missingField(w, "pluginId and surfaceId")
		return
	}
	if err := s.ctl().SubmitExtensionForm(r.Context(), pluginID, surfaceID, req.Values); err != nil {
		saveFailed(w, http.StatusUnprocessableEntity, "extension.form_rejected", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
