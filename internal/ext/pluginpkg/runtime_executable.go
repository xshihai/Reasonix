package pluginpkg

import (
	"os"
	"runtime"
)

// RuntimeExecutableSuffixes lists, in order, the suffixes the host appends to a
// runtime command whose exact path does not exist. Windows starts a program
// only under a name that carries an executable extension, so a manifest that
// addresses its sidecar as ${REASONIX_PLUGIN_ROOT}/bin/tapd has to reach
// bin/tapd.exe there; POSIX starts the exact name, so the list is empty.
func RuntimeExecutableSuffixes() []string {
	if runtime.GOOS == "windows" {
		return []string{".exe"}
	}
	return nil
}

// ResolveRuntimeExecutable returns the file the host should launch for an
// expanded runtime command: the path as written when it is a regular file, else
// the first platform suffix that names one, else the command unchanged so
// callers report what the manifest said. It never searches PATH.
func ResolveRuntimeExecutable(command string) string {
	if isRegularFile(command) {
		return command
	}
	for _, suffix := range RuntimeExecutableSuffixes() {
		if candidate := command + suffix; isRegularFile(candidate) {
			return candidate
		}
	}
	return command
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
