#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$root/sidecar"
go build -o "$root/bin/cocos-project" .
echo "built: $root/bin/cocos-project"
