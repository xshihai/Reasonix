package pluginpkg

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Surface placements. A surface that names none falls back to rail, the narrow
// right column, so a summary card needs no ceremony.
const (
	PlacementRail      = "rail"
	PlacementComposer  = "composer"
	PlacementWorkbench = "workbench"
	PlacementAnchor    = "anchor"
)

// Surface renderers. Declarative nodes are drawn by host components; a web
// surface is a page in its own process and is allowed only in the workbench.
const (
	RenderDeclarative = "declarative"
	RenderWeb         = "web"
)

var surfacePlacements = []string{PlacementRail, PlacementComposer, PlacementWorkbench, PlacementAnchor}

var surfaceRenderers = []string{RenderDeclarative, RenderWeb}

// RuntimeUI is the ui block of a runtime: the surfaces this plugin adds to
// Studio. Surfaces are declared in the manifest, not only at initialize, so an
// install plan can show every placement before the process starts.
type RuntimeUI struct {
	Surfaces []UISurface `json:"surfaces"`
}

// UISurface is one surface. ID is stable inside the plugin and doubles as the
// caller identity a page presents to the host broker; republishing replaces the
// surface of the same ID rather than adding a second one.
type UISurface struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Placement string `json:"placement,omitempty"`
	Render    string `json:"render,omitempty"`
	// Entry is the page file, relative to the plugin root. Required for a web
	// surface and refused for a declarative one, which has no assets.
	Entry string `json:"entry,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

var surfaceID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

var rpcMethod = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

// Surfaces lists the declared surfaces, or nil when the runtime adds none.
func (rt *RuntimeSpec) Surfaces() []UISurface {
	if rt == nil || rt.UI == nil {
		return nil
	}
	return rt.UI.Surfaces
}

// HasWebSurface reports whether any surface is a page, which is what makes the
// install preview print a network policy.
func (rt *RuntimeSpec) HasWebSurface() bool {
	return slices.ContainsFunc(rt.Surfaces(), func(s UISurface) bool { return s.Render == RenderWeb })
}

// validateRuntimeUI holds declared surfaces to the placements and renderers
// Studio can mount. Both renderers need the ui capability: a manifest that
// declares surfaces without it is claiming a right it does not hold.
func validateRuntimeUI(rt *RuntimeSpec) error {
	if len(rt.RPC) > 0 {
		if !slices.Contains(rt.Capabilities, "ui") {
			return errors.New(`runtime.rpc needs "ui" in runtime.capabilities`)
		}
		if err := validateRPCMethods(rt.RPC); err != nil {
			return err
		}
	}
	if len(rt.Surfaces()) == 0 {
		return nil
	}
	if !slices.Contains(rt.Capabilities, "ui") {
		return errors.New(`runtime.ui needs "ui" in runtime.capabilities`)
	}
	seen := map[string]bool{}
	for i := range rt.UI.Surfaces {
		if err := validateSurface(fmt.Sprintf("runtime.ui.surfaces[%d]", i), &rt.UI.Surfaces[i], seen); err != nil {
			return err
		}
	}
	return nil
}

func validateSurface(at string, s *UISurface, seen map[string]bool) error {
	s.ID = strings.TrimSpace(s.ID)
	if !surfaceID.MatchString(s.ID) {
		return fmt.Errorf("%s.id %q must match %s", at, s.ID, surfaceID)
	}
	if seen[s.ID] {
		return fmt.Errorf("%s.id %q is declared twice", at, s.ID)
	}
	seen[s.ID] = true
	s.Title = strings.TrimSpace(s.Title)
	if s.Title == "" {
		return fmt.Errorf("%s.title is required", at)
	}
	s.Placement = strings.TrimSpace(s.Placement)
	if s.Placement == "" {
		s.Placement = PlacementRail
	}
	if !slices.Contains(surfacePlacements, s.Placement) {
		return fmt.Errorf("%s.placement: unknown placement %q (want one of: %s)", at, s.Placement, strings.Join(surfacePlacements, ", "))
	}
	s.Render = strings.TrimSpace(s.Render)
	if s.Render == "" {
		s.Render = RenderDeclarative
	}
	if !slices.Contains(surfaceRenderers, s.Render) {
		return fmt.Errorf("%s.render: unknown renderer %q (want one of: %s)", at, s.Render, strings.Join(surfaceRenderers, ", "))
	}
	s.Icon = strings.TrimSpace(s.Icon)
	if s.Placement == PlacementWorkbench && s.Render != RenderWeb {
		return fmt.Errorf("%s: placement %q takes web pages only; a declarative surface belongs in %s, %s, or %s",
			at, PlacementWorkbench, PlacementRail, PlacementComposer, PlacementAnchor)
	}
	switch s.Render {
	case RenderWeb:
		if s.Placement != PlacementWorkbench {
			return fmt.Errorf("%s: a web surface is only allowed at placement %q, not %q", at, PlacementWorkbench, s.Placement)
		}
		return validateSurfaceEntry(at, s)
	default:
		if s.Entry != "" {
			return fmt.Errorf("%s.entry is only valid for render %q; declarative surfaces are drawn by host components", at, RenderWeb)
		}
		return nil
	}
}

// validateSurfaceEntry keeps a page path inside the plugin root. The check is
// lexical here and repeated on disk by checkSurfaceEntries, because a symlink
// can only be judged against the filesystem.
func validateSurfaceEntry(at string, s *UISurface) error {
	entry := strings.TrimSpace(s.Entry)
	if entry == "" {
		return fmt.Errorf("%s.entry is required for a web surface", at)
	}
	if strings.ContainsRune(entry, '\\') {
		return fmt.Errorf("%s.entry %q must be a slash-separated path", at, entry)
	}
	if path.IsAbs(entry) || filepath.IsAbs(entry) {
		return fmt.Errorf("%s.entry %q must be relative to the plugin root", at, entry)
	}
	cleaned := path.Clean(entry)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return fmt.Errorf("%s.entry %q escapes the plugin root", at, entry)
	}
	s.Entry = cleaned
	return nil
}

func validateRPCMethods(methods []string) error {
	seen := map[string]bool{}
	for i, raw := range methods {
		method := strings.TrimSpace(raw)
		if !rpcMethod.MatchString(method) {
			return fmt.Errorf("runtime.rpc[%d] %q must be a dotted lowercase method name, such as tasks.list", i, raw)
		}
		if seen[method] {
			return fmt.Errorf("runtime.rpc[%d] %q is listed twice", i, method)
		}
		seen[method] = true
		methods[i] = method
	}
	return nil
}

// checkSurfaceEntries confirms each page exists inside the plugin root. A
// missing page is a warning for the same reason a missing skill directory is:
// one absent asset must not disable the whole package, but doctor reports it.
func checkSurfaceEntries(root string, rt *RuntimeSpec) ([]string, error) {
	if rt == nil || rt.UI == nil {
		return nil, nil
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = filepath.Clean(root)
	}
	var warnings []string
	for _, s := range rt.Surfaces() {
		if s.Render != RenderWeb {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(s.Entry))
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("surface %q entry %q does not exist", s.ID, s.Entry))
			continue
		}
		if !pathWithinRoot(resolvedRoot, resolved) {
			return warnings, fmt.Errorf("surface %q entry %q escapes the plugin root through a symlink", s.ID, s.Entry)
		}
		if info, statErr := os.Stat(abs); statErr != nil {
			warnings = append(warnings, fmt.Sprintf("surface %q entry %q is not readable", s.ID, s.Entry))
		} else if info.IsDir() {
			warnings = append(warnings, fmt.Sprintf("surface %q entry %q is a directory; name the page file", s.ID, s.Entry))
		}
	}
	return warnings, nil
}
