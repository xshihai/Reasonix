package uihub

import (
	"encoding/json"
	"errors"
	"sort"

	"reasonix/internal/contract/event"
	"reasonix/internal/ext/extension/protocol"
)

const maxRememberedSurfaces = 64

var ErrSurfaceLimit = errors.New("surface.limit_exceeded")

type surfaceRecord struct {
	plugin, session string
	generation      uint64
	data            json.RawMessage
}

func (h *Hub) rememberSurface(p *event.ExtensionSurfacePayload) (bool, error) {
	var data json.RawMessage
	if p.Kind != event.ExtensionSurfaceNotification {
		var err error
		data, err = json.Marshal(p)
		if err != nil {
			return false, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if p.SessionID != h.sessionID || p.Generation != h.generation || h.crashed[p.PluginID] || h.owner.Gate.IsStale(p.Generation) {
		return false, nil
	}
	if p.Kind == event.ExtensionSurfaceNotification {
		return true, nil
	}
	key := p.PluginID + "\x00" + p.SurfaceID
	if _, exists := h.surfaces[key]; !exists && len(h.surfaces) >= maxRememberedSurfaces {
		return false, ErrSurfaceLimit
	}
	h.surfaces[key] = surfaceRecord{p.PluginID, p.SessionID, p.Generation, data}
	return true, nil
}

// ForgetSurfaces drops every remembered surface: they belonged to the
// conversation the controller just left, and none of them travels to the next.
func (h *Hub) ForgetSurfaces() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.surfaces = map[string]surfaceRecord{}
	h.opened = map[string]bool{}
}

// Surfaces returns isolated copies; retired generations expose identity only.
// A page the user opened is host-owned state: it stays replayable across an
// extension generation and disappears when its conversation is left.
func (h *Hub) Surfaces() []event.ExtensionSurfacePayload {
	h.mu.Lock()
	defer h.mu.Unlock()
	keys := make([]string, 0, len(h.surfaces))
	for k, p := range h.surfaces {
		if p.session == h.sessionID {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]event.ExtensionSurfacePayload, 0, len(keys)+len(h.opened))
	served := map[string]bool{}
	for _, k := range keys {
		record := h.surfaces[k]
		var p event.ExtensionSurfacePayload
		if json.Unmarshal(record.data, &p) != nil {
			continue
		}
		served[k] = true
		if record.generation == h.generation && !h.crashed[record.plugin] && !h.owner.Gate.IsStale(record.generation) {
			out = append(out, p)
			continue
		}
		out = append(out, event.ExtensionSurfacePayload{Code: event.SurfaceExpired, PluginID: p.PluginID, SurfaceID: p.SurfaceID, SessionID: p.SessionID, Generation: p.Generation, Kind: p.Kind})
	}
	opened := make([]string, 0, len(h.opened))
	for key := range h.opened {
		opened = append(opened, key)
	}
	sort.Strings(opened)
	for _, key := range opened {
		if served[key] {
			continue
		}
		plugin, id, ok := splitPageKey(key)
		if !ok {
			continue
		}
		if page, declared := h.pages[plugin][id]; declared {
			out = append(out, h.declaredPageLocked(plugin, page))
		}
	}
	return out
}

func (h *Hub) declaredPageLocked(plugin string, page PageDecl) event.ExtensionSurfacePayload {
	return event.ExtensionSurfacePayload{
		PluginID:   plugin,
		SurfaceID:  page.ID,
		SessionID:  h.sessionID,
		Generation: h.generation,
		Kind:       event.ExtensionSurfaceView,
		View:       &event.ExtensionViewSurface{Slot: protocol.PageSlot, Entry: page.Entry, Title: page.Title},
	}
}

func (h *Hub) expireSurfacesLocked(plugin string) {
	for key, record := range h.surfaces {
		if plugin != "" && record.plugin != plugin {
			continue
		}
		var p event.ExtensionSurfacePayload
		if json.Unmarshal(record.data, &p) != nil {
			continue
		}
		p = event.ExtensionSurfacePayload{Code: event.SurfaceExpired, PluginID: p.PluginID, SurfaceID: p.SurfaceID, SessionID: p.SessionID, Generation: p.Generation, Kind: p.Kind}
		record.data, _ = json.Marshal(p)
		h.surfaces[key] = record
	}
}
