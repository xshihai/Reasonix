import { useSyncExternalStore } from "react";

// Off unless this machine turned it on. Git work costs the kernel a request per
// read, so a workspace whose owner never looks at changes asks for it by name.
const GIT_ENABLED_KEY = "rx-git-enabled";
const gitEnabledListeners = new Set<() => void>();
let transientGitEnabled = false;
let gitEnabledStorageFailed = false;

export function gitEnabled(): boolean {
  if (gitEnabledStorageFailed) return transientGitEnabled;
  try {
    return localStorage.getItem(GIT_ENABLED_KEY) === "on";
  } catch {
    return transientGitEnabled;
  }
}

export function setGitEnabled(on: boolean): void {
  transientGitEnabled = on;
  try {
    localStorage.setItem(GIT_ENABLED_KEY, on ? "on" : "off");
    gitEnabledStorageFailed = false;
  } catch {
    gitEnabledStorageFailed = true;
  }
  gitEnabledListeners.forEach((fn) => fn());
}

function subscribeGitEnabled(fn: () => void): () => void {
  gitEnabledListeners.add(fn);
  const storage = (event: StorageEvent) => {
    if (event.key === GIT_ENABLED_KEY || event.key === null) fn();
  };
  window.addEventListener("storage", storage);
  return () => {
    gitEnabledListeners.delete(fn);
    window.removeEventListener("storage", storage);
  };
}

export function useGitEnabled(): boolean {
  return useSyncExternalStore(subscribeGitEnabled, gitEnabled, gitEnabled);
}
