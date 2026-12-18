$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
go -C "$root\sidecar" build -o "$root\bin\cocos-project.exe" .
Write-Output "built: $root\bin\cocos-project.exe"
