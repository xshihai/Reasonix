# Builds the sidecar into bin/, where reasonix-plugin.json expects it.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Push-Location (Join-Path $root 'sidecar')
try {
    New-Item -ItemType Directory -Force -Path (Join-Path $root 'bin') | Out-Null
    go build -o (Join-Path $root 'bin\tapd.exe') .
    if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw "go test failed ($LASTEXITCODE)" }
} finally {
    Pop-Location
}
Write-Output "built $root\bin\tapd.exe"
