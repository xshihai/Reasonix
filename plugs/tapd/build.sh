#!/usr/bin/env sh
# Builds the sidecar into bin/. The manifest addresses it as bin/tapd on every
# platform: this script writes that exact name, build.ps1 writes bin/tapd.exe
# and the host resolves the suffix (pluginpkg.ResolveRuntimeExecutable).
set -eu
root="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$root/bin"
(cd "$root/sidecar" && go build -o "$root/bin/tapd" . && go test ./...)
echo "built $root/bin/tapd"
