package boot

import (
	"path/filepath"
	"runtime"
	"strings"

	"reasonix/internal/base/workspaceid"
	"reasonix/internal/contract/config"
	"reasonix/internal/contract/tool"
	"reasonix/internal/platform/browser"
	"reasonix/internal/tools/builtin"
)

// browserWithoutEngine reports whether this host could only ever answer
// browser.engine_missing, so the tools should stay out of the schema rather than
// be offered and then refuse on the first call. A phone is that host: it ships
// no Chromium-family binary, and its WebView is not a process this pool can
// launch and drive.
func browserWithoutEngine(goos, executable string) bool {
	if goos != "android" {
		return false
	}
	return strings.TrimSpace(executable) == ""
}

// browserGoos is the host the engine check answers for. A variable so the branch
// above can be exercised on a machine that is not the host in question: the
// check itself already takes its platform as an argument, and this is the one
// caller that has to read it from the build.
var browserGoos = func() string { return runtime.GOOS }

// browserPool is process-wide: controllers on one workspace share its
// profile, and a profile admits one browser process.
var browserPool = &browser.Pool{}

// bindBrowser gives the browser a session for this workspace and reports whether
// the agent may use it. The two are separate: with [tools] browser_tools off the
// tools stay out of the schema yet the session is still built, so a person
// clicking a link in a plugin page reaches it. No workspace, profile root, or
// launchable engine on this platform leaves no session for anyone.
func bindBrowser(reg *tool.Registry, conf *config.Config, root string, reused *browser.Session) (*browser.Session, bool) {
	profiles := conf.Roots().BrowserProfilesDir()
	if root == "" || profiles == "" || browserWithoutEngine(browserGoos(), conf.Browser.Executable) {
		// Out of the schema, not merely unbound: `addBuiltins` seeds every
		// built-in first, so declining to bind leaves the copies whose only
		// answer is `browser.engine_missing`.
		suspendBrowserTools(reg)
		return nil, false
	}
	offered := conf.Tools.BrowserToolsEnabled()
	if !offered {
		suspendBrowserTools(reg)
	}
	session := reused
	if session == nil {
		session = browser.NewSession(browser.Config{
			Launch: browser.LaunchSpec{
				Executable: conf.Browser.Executable,
				ProfileDir: filepath.Join(profiles, strings.ReplaceAll(workspaceid.Key(root), ":", "-")),
				Headless:   conf.Browser.Headless,
			},
			Roots: []string{root},
			Pool:  browserPool,
		})
	}
	if offered {
		for _, t := range builtin.BrowserTools(session) {
			reg.Add(t)
		}
	}
	return session, offered
}

// suspendBrowserTools takes the browser tools out of the registry and keeps them
// out: suspended rather than removed, so a later `Add` — an MCP handshake, a
// preset binding its own set — cannot put the unbound copies straight back.
func suspendBrowserTools(reg *tool.Registry) {
	for _, t := range builtin.BrowserTools(nil) {
		reg.SuspendPrefix(t.Name())
	}
}

// SetBrowserHost routes every browser this process starts through a window
// that draws them, instead of launching one.
func SetBrowserHost(dial browser.EndpointDialer) { browserPool.SetEndpoint(dial) }

// renderRoot is where the executor opens a page it wrote to look at it: the
// workspace, when the agent has a browser offered to it and a model that can see
// the screenshot. Either missing, a look is nothing it could owe. A session the
// person holds alone does not qualify: turning the browser tools off must not
// leave the agent opening pages it was told it has no browser for.
func renderRoot(session *browser.Session, offered bool, entry *config.ProviderEntry, root string) string {
	if session == nil || !offered || entry == nil || !config.EffectiveVision(entry) {
		return ""
	}
	return root
}
