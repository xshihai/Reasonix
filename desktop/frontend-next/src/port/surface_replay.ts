import type { ExtensionSurface } from "./wire";

// GET /extensions/surfaces: the surfaces a session had, and whether the kernel
// can say that is all of them. "dropped" means a surface frame was refused after
// the session's log reached its retention cap; a log that merely reached the cap
// says nothing.
export interface ExtensionSurfaceReplay {
  surfaces: ExtensionSurface[];
  incomplete?: "dropped";
}

// GET /extensions/pages: what a plugin declared and the user may open. A page
// listed here is not open in this conversation until it is opened explicitly.
export interface ExtensionPageEntry {
  pluginId: string;
  surfaceId: string;
  title: string;
  entry: string;
  /** A Studio icon name, or a plugin-relative image path. */
  icon?: string;
}
