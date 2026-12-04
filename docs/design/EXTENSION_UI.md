---
owner: @esengine
backup: @SivanCola
status: active
reviewed: 2026-12-04
---

# Extension UI framework

## Purpose

Define how a v2 code extension contributes UI to Studio, how that UI obtains data, and how it is
removed.

This document covers the manifest surface, the four placements, the two renderers, the host broker,
and the guest page policy. Wire messages are specified in `EXTENSION_PROTOCOL.md`; package
installation and trust are specified in `PLUGIN_PACKAGES.md`.

Scope is the desktop frontend. TUI and ACP degrade as described in "Degradation".

## Principles

1. Extensions MUST NOT execute code in the host renderer. Declarative nodes are rendered by host
   components; a page runs in its own process.
2. Extension pages MUST NOT hold credentials and MUST NOT reach a kernel route. The kernel cookie
   lives in another session partition.
3. Every surface MUST declare one placement. A surface that declares none SHOULD fall back to
   `rail`.
4. Closing, disabling, reloading, and uninstalling MUST remove surfaces, views, timers, and window
   state. A contribution without a disposer is a defect.
5. `runtime.capabilities` MUST list every capability the extension uses. The install preview MUST
   print that list unchanged.

## Manifest

```json
{
  "apiVersion": "reasonix.io/plugin/v2",
  "name": "pm-tapd",
  "version": "0.3.0",
  "runtime": {
    "command": "${REASONIX_PLUGIN_ROOT}/bin/tapd",
    "capabilities": ["tools", "ui", "secrets", "session.submit"],
    "tools": [
      { "name": "tapd_list", "description": "List assigned items", "inputSchema": {}, "readOnly": true }
    ],
    "rpc": ["tasks.list", "tasks.get", "tasks.update", "auth.status"],
    "ui": {
      "surfaces": [
        { "id": "board", "title": "TAPD board", "placement": "workbench", "render": "web", "entry": "web/index.html" },
        { "id": "summary", "title": "My work", "placement": "rail", "render": "declarative" }
      ]
    }
  }
}
```

| Field | Meaning |
| --- | --- |
| `runtime.rpc` | Methods a page or view MAY call. Anything else is refused by the broker. |
| `runtime.ui.surfaces[].id` | Stable identity, scoped to the plugin. Reuse on republish. |
| `runtime.ui.surfaces[].placement` | `rail`, `composer`, `workbench`, or `anchor`. |
| `runtime.ui.surfaces[].render` | `declarative` or `web`. |
| `runtime.ui.surfaces[].entry` | Required for `web`; MUST resolve inside the plugin root. |
| `runtime.ui.surfaces[].icon` | Optional Studio icon name, or a plugin-relative image path (SVG/PNG/JPEG/WebP/GIF). A path renders through `reasonix-plugin://<plugin>/<path>`; omitted or unreadable falls back to the plug icon. |

## Placements

| Placement | Position | Renderers | Notes |
| --- | --- | --- | --- |
| `rail` | Right workspace rail, last group | both | Narrow column; summaries only. |
| `composer` | Band above the prompt input | declarative | Single line. |
| `workbench` | A tab in the workbench | `web` only | Full page. Declarative is refused here. |
| `anchor` | Body of one tool card | declarative | Value is `tool:<callId>`. |

A `web` surface outside `workbench` SHOULD be refused rather than scaled down.

## Declarative renderer

Node vocabulary, in order of support: `text`, `markdown`, `row`, `stack`, `kv`, `meter`, `pip`,
`button`, `divider`. Proposed additions, gated on the protocol change: `table`, `field`,
`editable_text`, `diff_preview`, `comparison`, `dashboard`.

1. Limits: 200 nodes, depth 8, 4000 characters per text node.
2. Layout is `row` and `stack` only. Nodes MUST NOT carry size, position, or colour; `tone` is the
   only styling input.
3. A `button` MUST name a declared UI action. `field` values MUST travel to the extension through
   action arguments.
4. Republish MUST replace the surface of the same `id`. The frontend preserves scroll per surface
   and rebuilds the runtime when the body changes.

## Web renderer

1. The page MUST load in a `WebContentsView` with `sandbox: true`, `contextIsolation: true`,
   `nodeIntegration: false`, and a partition of `persist:plugin:<name>`.
2. Assets MUST be served from `reasonix-plugin://<name>/`, registered as a standard and secure
   scheme, confined to the plugin root.
3. Navigation MUST be restricted to that scheme. `setWindowOpenHandler` MUST deny; external links
   open in the system browser after user approval.
4. Permission requests MUST be denied by default. Camera, microphone, and location MUST remain
   denied.
5. `script-src` MUST stay `'self'`. Remote scripts, inline scripts, and CDN imports are refused.

## Guest page network

A guest page MAY reach any `https` origin. The extension process already has unrestricted network
access, so blocking the page adds no protection against the author; it is kept only where it prevents
silent third-party traffic.

1. The page MUST stay in its own partition. This, not the content security policy, is what keeps it
   away from kernel routes.
2. The page MUST NOT receive a token. Credentials stay in the extension process.
3. `script-src 'self'` MUST hold. Remote code is a new capability, not a data path.
4. The response MUST carry this policy:

```
default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline';
img-src 'self' data: https:; font-src 'self' https:; media-src https:;
connect-src https:; frame-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'
```

5. The install preview MUST print `network: any` for a plugin with a web surface.
6. The host SHOULD record the scheme and host of each outbound request, without path or query, for
   attribution.

## Broker

One route carries every data request from a page or view.

```
POST /plugins/{plugin}/rpc
{"method":"tasks.list","args":{"cursor":null,"limit":50},"surface":"board"}
```

1. The broker MUST refuse a plugin that is not installed and enabled, a method not listed in
   `runtime.rpc`, and a caller that does not own the surface.
2. Limits: 256 KiB request, 4 MiB response, 30 s, 4 concurrent calls, 60 calls per minute per
   plugin per session.
3. The broker MUST append one trajectory row per call with method, duration, byte count, and
   outcome. Arguments and responses MUST NOT be recorded.
4. A reply for a superseded generation MUST be dropped.
5. Read methods SHOULD be idempotent and cacheable. Write methods MUST accept `expected_version`
   and `request_id` so a retry cannot apply twice.
6. Long work MUST return a job handle within the timeout; progress travels through
   `host/ui/publish`, never through a held request.

| Error code | Meaning |
| --- | --- |
| `rpc.denied` | Method absent from the manifest or caller not the owner. |
| `rpc.unknown_method` | Method not implemented by the extension. |
| `rpc.invalid_args` | Arguments do not match the method contract. |
| `rpc.timeout` | No reply inside the limit. |
| `rpc.busy` | Concurrency or rate limit reached. |
| `rpc.upstream` | Upstream refused or failed; the extension supplies a message. |

## Lifecycle

1. Opening a surface starts or attaches the extension generation and mounts the placement.
2. Closing a surface destroys the view and notifies the extension, which MAY stop polling.
3. A reload or crash MUST show the last published body as expired, not as a blank frame, and MUST
   return to live after the next publish.
4. Disabling or uninstalling MUST close every view, stop the process, and clear stored placements.
5. Surface placements MUST persist across windows; a placement with no live surface MUST be skipped.
6. A declared workbench `web` page is a catalog entry listed by `GET /extensions/pages`.
7. Listing a page never mounts a view. `POST /extensions/pages/open` creates the session surface.
8. An opened page is host-owned state: it replays across an extension generation and leaves with
   the conversation, including one left by an `/resume` that switched conversations.
9. `POST /extensions/pages/close` removes the open record and any live publication for that page,
   so replay cannot bring the tab back.
10. A page's broker calls go to the runtime the pane that shows it was built from, so the same page
    is answerable from every pane and every conversation.
11. A failed page load MUST be shown in the pane that opened it; a view that never became visible
    is a defect, not an empty state.

## Secrets

1. The host stores per-user keys at `<reasonix-home>/plugin-secrets/<name>.json`, mode 0600, and
   injects them into the runtime's environment at launch as `REASONIX_SECRET_<KEY>`.
2. A plugin MAY store at most 16 keys of at most 8 KiB each, named `[A-Z][A-Z0-9_]*`. The name is
   already an environment-variable segment, so no second transformation happens at launch.
3. Injection happens only for a runtime whose manifest lists the `secrets` capability: a key file
   left behind by a narrowed manifest hands nothing over.
4. Values MUST NOT appear in a page, a surface payload, a trajectory row, a log line, or a manifest.
5. Uninstalling MUST delete the file; disabling MUST keep it, because disabling keeps plugin data.
6. Keys are read at launch. A runtime that needs rotation either restarts or, later, asks through
   `host/secret/*`, which is not part of this layer.

## Distribution

An internal index is a static JSON document; no marketplace service is required.

```json
[{ "id": "pm-tapd", "owner": "platform", "repo": "git@git.corp:tools/tapd-plugin.git", "ref": "<40-char commit>" }]
```

```
reasonix plugin install <repo> --ref <commit>
reasonix plugin verify pm-tapd
reasonix plugin disable pm-tapd
```

1. Installation MUST pin a commit. Installing from a branch is refused.
2. `verify` MUST print capabilities, RPC methods, surfaces, placements, and the network policy.
3. `disable` MUST perform the cleanup in "Lifecycle" and keep plugin data.

## Degradation

| Frontend | Declarative | Web |
| --- | --- | --- |
| Desktop | Native components | `WebContentsView` |
| TUI | Text lines in the rail | One line naming the desktop-only surface |
| ACP | Markdown projection | One line naming the desktop-only surface |

A web surface SHOULD also declare a `commands` entry so a terminal user has a usable path.

## Non-goals

1. Extension code in the host renderer.
2. A per-extension HTTP server, port, or daemon.
3. Extension-defined kernel routes.
4. Remote or inline scripts in a guest page.
5. Detached extension windows. A `window` placement MAY be added later with its own capability.

## Enforcement

| Check | Covers |
| --- | --- |
| `make check` | Manifest schema, doc rules, action registry, i18n, file size |
| `reasonix plugin verify` | Capabilities, RPC, surfaces, network policy |
| Protocol tests | Broker limits, generation guard, error codes |
| Frontend tests | Placement mounting, disposer on close, expired state |

## Rollout

| Layer | State |
| --- | --- |
| Manifest: `runtime.rpc`, `runtime.ui.surfaces`, `secrets` capability, install preview | Implemented in `internal/ext/pluginpkg` |
| Secrets: per-user store, launch-time environment, uninstall cleanup | Implemented in `internal/ext/pluginpkg` + `sidecar` |
| Broker: `extension/rpc/call`, per-extension quotas, `Client.CallRPC` | Implemented in `protocol` + `sidecar` |
| Placements: rail, composer, workbench tab, anchor | Implemented in `src/ui/slots.ts`, `state/extension.ts`, `workbench_tabs.ts` |
| Web renderer: `reasonix-plugin://`, partition, navigation guard, CSP | Implemented in `desktop/electron/src/pluginpages.js` |
| Page transport: a view carrying `entry` publishes into a workbench tab | Implemented in `protocol.UIViewPayload`, `uihub`, `WorkbenchPanel` |
| Manual pages: declared entries listed as a catalog, opened per conversation, routed per pane runtime | Implemented in `uihub` (`Pages`, `DeclarePages`, `OpenPage`, `ClosePage`), `control`, `serve/extensions.go`, `desktop/electron/src/pluginpages.js` |
| Secrets over `host/secret/*` (a rotation channel) | Deliberately absent: the store is read once at launch and folded into the child's environment, so there is no protocol method whose only job is moving a secret |
| Worked example: `examples/tapd-board-kit` | Installable package + runtime that publishes its page and answers its broker call; `pluginpkg` and `serve` tests hold both halves |

A page reaches the workbench as a `view` whose `slot` is `workbench` and whose `entry` names a
file inside the plugin: the primitive `body` is omitted, because a page draws itself.

The host serves that file from the plugin's own origin, in the same partition the page gets on
every launch, and the tab's title comes from the view's `title`.

A launcher icon is a Studio icon name or a plugin-relative image path, served from
`reasonix-plugin://<plugin>/<path>`; an unreadable image falls back to the plug icon.

A manifest may declare `runtime.rpc` before the plugin answers a call, because the method list is
what an install preview shows; a call to an undeclared method refuses with `unknown_method`
rather than leaving the host.

`examples/tapd-board-kit` is the reference shape of a page plugin: `reasonix-plugin.json` declares
one `workbench`/`web` surface and one RPC method, `web/` holds the page, and `sidecar/` answers the
broker call.

Its publish on `session.start` through `HostUI.PublishPage` is optional. The declared surface makes
the page available from install; a publish only replaces the opened entry with a live record for the
session it names.

`plugs/tapd` is the installed, not-sample form of the same shape:

- a declared page the user opens from the workbench launcher;
- broker RPC for the page;
- model-callable tools declared under `runtime.tools`;
- `session.submit`, to hand a story to the conversation the workbench is showing.

The page's data path is the broker end to end:

1. `window.reasonix.rpc`, injected by `desktop/electron/src/pluginpreload.js`, reaches the main
   process.
2. The main process calls `POST /plugins/{name}/rpc` with the token it already holds.
3. The kernel routes that into the runtime's `extension/rpc/call`.

A page therefore never holds a credential and can only name methods on its own plugin.
