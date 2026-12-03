#Requires -Version 7.0
<#
.SYNOPSIS
  Builds, packs, signs and optionally publishes one Studio GitHub release.

.DESCRIPTION
  Builds the kernel and the app bundle at -Version, packs the installer and the
  portable zip, stages them into dist/release with the names studio-manifest
  resolves, signs every artifact with the minisign key the client verifies and
  writes latest.json.

  It then prints the release body and the asset list and asks once whether to
  publish. Answer no, or pass -NoPublish, and nothing leaves the machine.

  Two differences from .github/workflows/release-studio.yml are deliberate:

  1. latest.json is uploaded as a release asset. CI keeps it out and pushes it
     to the R2 mirror instead, because the 1.x updaters' last-resort URL is
     <repo>/releases/latest/download/latest.json and must keep answering 404.
     This script always creates the release with make_latest=false, so that URL
     still answers 404, while the app can resolve the manifest from the release
     itself and install without any mirror.
  2. Only the platforms present in dist/ are published. A release carrying one
     platform is still listed by the version panel for every platform, so the
     others are told there is no package for them until they get one.

.PARAMETER Version
  The release version without the tag prefix, e.g. 2.62.0. The tag is
  studio-v2.62.0 and must already exist locally.

.PARAMETER Dist
  Build output directory, relative to the repository root. Default: dist.

.PARAMETER Notes
  Release notes file. Default: release-notes/studio/<version>.md. It is
  required, because the panel shows this text as the changelog.

.PARAMETER Arch
  Windows architecture to pack when -BuildMissing builds the installer.

.PARAMETER SkipBuild
  Pack the bundle already in -Dist instead of rebuilding it. By default the
  script rebuilds everything from source first — the Go kernel, then the
  electron-builder --dir app around it, both at -Version — and removes the
  previous ReasonixStudio-* files in -Dist, so nothing stale can be signed.

.PARAMETER BuildMissing
  With -SkipBuild, pack the portable zip and the NSIS installer from
  dist/win-unpacked when dist has no installer. Requires the app bundle from a
  previous `pnpm run build:app`; the first run also downloads electron-builder's
  NSIS tooling.

.PARAMETER AllowUntagged
  Publish anyway when HEAD is not the tagged commit or the tree is dirty.
  Default is to refuse: a release must be reproducible from its tag.

.PARAMETER AllowDownloadOnly
  Publish a set with no updatable package (for example a portable zip alone).
  Such a release is a download page, not an update: every client is refused
  with update.no_package for this version.

.PARAMETER SkipSign
  Do not sign. The updater refuses unsigned artifacts, so this only makes sense
  for a private test release.

.PARAMETER Prerelease
  Mark the GitHub release as a prerelease.

.PARAMETER Publish
  Publish without asking. Needs a token in GH_TOKEN or GITHUB_TOKEN with
  contents:write on -Repo. Without this switch the script asks after printing
  the plan; the default answer is no.

.PARAMETER NoPublish
  Stage, sign and stop; do not even ask.

.PARAMETER Force
  Replace an existing release's notes and re-upload assets that already exist.

.EXAMPLE
  ./scripts/publish-studio.ps1 2.62.0

  Builds 2.62.0, packs, signs, then asks whether to publish.

.EXAMPLE
  ./scripts/publish-studio.ps1 2.62.0 -NoPublish

  The same, stopping before the question.

.EXAMPLE
  ./scripts/publish-studio.ps1 2.62.0 -SkipBuild -BuildMissing

  Packs the bundle already in dist/ — no rebuild — then asks.

.EXAMPLE
  $env:GH_TOKEN = 'ghp_...'
  ./scripts/publish-studio.ps1 2.62.0 -Rebuild -Publish

  Publishes studio-v2.62.0 with the Windows installer and portable zip.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$Version,

    [string]$Dist = 'dist',
    [string]$Repo = 'xshihai/Reasonix',
    [string]$Notes,

    [ValidateSet('amd64', 'arm64')]
    [string]$Arch = 'amd64',

    [switch]$BuildMissing,
    [switch]$SkipBuild,
    [switch]$AllowUntagged,
    [switch]$AllowDownloadOnly,
    [switch]$SkipSign,
    [switch]$Prerelease,
    [switch]$Publish,
    [switch]$NoPublish,
    [switch]$Force
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$artifactPrefix = 'ReasonixStudio-'

# ---------------------------------------------------------------- helpers ---

function Invoke-Native {
    param(
        [Parameter(Mandatory)][string]$Exe,
        [Parameter(Mandatory)][string[]]$Arguments,
        [Parameter(Mandatory)][string]$WorkingDirectory,
        [string]$LogPath
    )
    Push-Location -LiteralPath $WorkingDirectory
    try {
        if (-not $LogPath) {
            & $Exe @Arguments
        }
        else {
            & $Exe @Arguments 2>&1 | Tee-Object -FilePath $LogPath
        }
        if ($LASTEXITCODE -ne 0) {
            throw "$Exe $($Arguments -join ' ') failed with exit code $LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}

function ConvertTo-ReleaseName {
    param([Parameter(Mandatory)][string]$Name)
    if ($Name -match '-(ia32|x86)([.-])') {
        throw "$Name is a 32-bit build; Studio publishes only amd64 and arm64"
    }
    return $Name -replace '-x64([.-])', '-amd64$1'
}

# Candidate artifacts are the files the release publishes. electron-builder's
# intermediates (the nsis .7z, blockmaps) and anything already signed are not:
# the release counts files by this prefix, so one extra hides a missing one.
function Get-CandidateArtifacts {
    param([Parameter(Mandatory)][string]$Directory)
    Get-ChildItem -LiteralPath $Directory -File |
        Where-Object {
            $_.Name.StartsWith($artifactPrefix) -and
            -not $_.Name.EndsWith('.minisig') -and
            -not $_.Name.EndsWith('.7z') -and
            -not $_.Name.EndsWith('.blockmap') -and
            $_.Name -ne 'latest.json'
        }
}

# The application reports app.getVersion(), which reads package.json inside
# app.asar. The exe's own metadata is not that answer: electron-builder re-stamps
# it from extraMetadata, so a bundle can carry a version it does not report.
function Get-PackagedVersion {
    param([Parameter(Mandatory)][string]$Unpacked)
    $archive = Join-Path $Unpacked 'resources/app.asar'
    if (-not (Test-Path -LiteralPath $archive)) {
        return ''
    }
    $modules = Join-Path $root 'desktop/electron/node_modules/.pnpm'
    $asar = Get-ChildItem -LiteralPath $modules -Directory -Filter '@electron+asar@*' -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if (-not $asar) {
        return ''
    }
    $module = Join-Path $asar.FullName 'node_modules/@electron/asar'
    $read = & node -e "const a = require(process.argv[1]); const j = JSON.parse(a.extractFile(process.argv[2], 'package.json').toString()); process.stdout.write(j.version || '')" $module $archive
    return "$read".Trim()
}

function Get-RebuildHint {
    param([Parameter(Mandatory)][string]$Version)
    $arch = if ($Arch -eq 'arm64') { '--arm64' } else { '--x64' }
    return "cd desktop/electron; `$env:REASONIX_VERSION='$Version'; pnpm run build:host; pnpm exec electron-builder --dir $arch --config.extraMetadata.version=$Version"
}

# electron-builder copies the kernel it finds in desktop/electron/bin instead of
# building it, so a bundle can carry a kernel from any older commit: one that
# names another catalog, or another signing key. The repository the client polls
# is a constant in the kernel, so its presence is the cheap proof the kernel is
# not stale.
function Assert-KernelCatalog {
    param(
        [Parameter(Mandatory)][string]$Unpacked,
        [Parameter(Mandatory)][string]$Version
    )
    $kernel = Join-Path $Unpacked 'resources/bin/reasonix-studio-host.exe'
    if (-not (Test-Path -LiteralPath $kernel)) {
        return
    }
    $source = Get-Content -LiteralPath (Join-Path $root 'internal/platform/update/github.go') -Raw
    if ($source -notmatch 'GitHubRepo\s*=\s*"([^"]+)"') {
        return
    }
    $catalog = "$($Matches[1])/releases"
    if (-not (Select-String -LiteralPath $kernel -Pattern $catalog -SimpleMatch -Quiet)) {
        throw "the kernel in win-unpacked does not name $catalog, so it is older than the code being released. Rebuild with -Rebuild, or by hand: $(Get-RebuildHint $Version)"
    }
}

# electron-builder copies the kernel it finds in desktop/electron/bin, and
# packaging only reads what is in win-unpacked, so a release is only as fresh as
# those two directories. This rebuilds both, in the order CI does: the kernel
# first (it is an extra resource, not a build input), then the app around it.
function Build-AppBundle {
    param(
        [Parameter(Mandatory)][string]$Version,
        [Parameter(Mandatory)][string]$Architecture,
        [Parameter(Mandatory)][string]$DistDirectory
    )
    $electronDir = Join-Path $root 'desktop/electron'
    $builder = Join-Path $electronDir 'node_modules/.bin/electron-builder.CMD'
    if (-not (Test-Path -LiteralPath $builder)) {
        throw "electron-builder is not installed; run: cd desktop/electron && pnpm install"
    }
    $pnpm = (Get-Command pnpm -ErrorAction SilentlyContinue | Select-Object -First 1).Source
    if (-not $pnpm) {
        throw "pnpm is not on PATH; install it with: corepack enable"
    }
    $ebArch = if ($Architecture -eq 'arm64') { '--arm64' } else { '--x64' }
    $buildLog = Join-Path $DistDirectory 'publish-build.log'
    Write-Host "rebuilding the kernel and the $Architecture app bundle at $Version"

    # build:host reads the version from here. Left unset, the kernel reports
    # "dev" and refuses to install a remote kernel from any release.
    $saved = @{}
    foreach ($name in 'REASONIX_VERSION', 'ELECTRON_MIRROR', 'ELECTRON_BUILDER_BINARIES_MIRROR', 'CGO_ENABLED') {
        $saved[$name] = [Environment]::GetEnvironmentVariable($name)
    }
    $env:REASONIX_VERSION = $Version
    # electron-builder fetches Electron and its NSIS tooling on a cold cache.
    # Only default to a mirror: an explicit choice wins.
    if (-not $env:ELECTRON_MIRROR) {
        $env:ELECTRON_MIRROR = 'https://npmmirror.com/mirrors/electron/'
    }
    if (-not $env:ELECTRON_BUILDER_BINARIES_MIRROR) {
        $env:ELECTRON_BUILDER_BINARIES_MIRROR = 'https://npmmirror.com/mirrors/electron-builder-binaries/'
    }
    try {
        $driver = Join-Path $electronDir 'bin/cua-driver.exe'
        if (Test-Path -LiteralPath $driver) {
            Invoke-Native $pnpm @('run', 'build:host') $electronDir -LogPath $buildLog
        }
        else {
            # build:host downloads the pinned CUA driver before it compiles, so
            # on a machine without GitHub access that download is the whole
            # build. The kernel itself is one go build: do that, and say what
            # the bundle ends up without.
            Write-Warning "desktop/electron/bin has no cua-driver.exe; this bundle ships without computer-use support (CI releases include it)"
            $env:CGO_ENABLED = '0'
            Invoke-Native 'go' @(
                'build', '-ldflags', "-s -w -X main.version=$Version",
                '-o', 'desktop/electron/bin/', './cmd/reasonix-studio-host'
            ) $root -LogPath $buildLog
        }
        Invoke-Native $builder @(
            '--dir', $ebArch,
            "--config.extraMetadata.version=$Version", "--config.directories.output=$DistDirectory"
        ) $electronDir -LogPath $buildLog
    }
    finally {
        foreach ($name in $saved.Keys) {
            [Environment]::SetEnvironmentVariable($name, $saved[$name])
        }
    }
}

function Build-WindowsPackages {
    param(
        [Parameter(Mandatory)][string]$Version,
        [Parameter(Mandatory)][string]$Architecture,
        [Parameter(Mandatory)][string]$DistDirectory
    )
    $unpacked = Join-Path $DistDirectory 'win-unpacked'
    if (-not (Test-Path -LiteralPath $unpacked)) {
        throw "$DistDirectory has no installer and no win-unpacked to pack one from; build the bundle first: cd desktop/electron && pnpm run build:app"
    }
    $ebArch = if ($Architecture -eq 'arm64') { '--arm64' } else { '--x64' }
    $packaged = Get-PackagedVersion $unpacked
    if ($packaged -and -not $packaged.StartsWith(($Version -split '-')[0])) {
        throw "win-unpacked reports $packaged, not $Version, so the released app would offer itself as an update. Rebuild with -Rebuild, or by hand: $(Get-RebuildHint $Version)"
    }
    $electronDir = Join-Path $root 'desktop/electron'
    # The shim, not `pnpm exec`: PowerShell loses the dots in a harness argument
    # such as -c.extraMetadata.version, and electron-builder then reads the rest
    # as a config file path.
    $builder = Join-Path $electronDir 'node_modules/.bin/electron-builder.CMD'
    if (-not (Test-Path -LiteralPath $builder)) {
        throw "electron-builder is not installed; run: cd desktop/electron && pnpm install"
    }
    $zipSrc = Join-Path $DistDirectory '.zip-src'
    $zipOut = Join-Path $DistDirectory '.zip-out'
    $buildLog = Join-Path $DistDirectory 'publish-build.log'
    Remove-Item -Recurse -Force -LiteralPath $zipSrc, $zipOut -ErrorAction SilentlyContinue

    # The zip is packed from its own copy: NSIS writes elevate.exe into the tree
    # it packs, and a zip read beside that would hold it or not by timing.
    Copy-Item -Recurse -LiteralPath $unpacked -Destination $zipSrc
    $previousFilter = $env:ELECTRON_BUILDER_7Z_FILTER
    # The arm64 installer has to be packed with the BCJ filter: 7-Zip applies an
    # ARM64 filter by default, the NSIS extractor cannot decode it, and the
    # installer then exits 0 with every executable missing.
    $env:ELECTRON_BUILDER_7Z_FILTER = if ($Architecture -eq 'arm64') { 'BCJ' } else { '' }
    $env:CSC_IDENTITY_AUTO_DISCOVERY = 'false'
    try {
        try {
            Invoke-Native $builder @(
                '--prepackaged', $zipSrc, '--win', 'zip', $ebArch,
                "--config.extraMetadata.version=$Version", "--config.directories.output=$zipOut"
            ) $electronDir -LogPath $buildLog
            Invoke-Native $builder @(
                '--prepackaged', $unpacked, '--win', 'nsis', $ebArch,
                "--config.extraMetadata.version=$Version", "--config.directories.output=$DistDirectory"
            ) $electronDir -LogPath $buildLog
            $zip = Get-ChildItem -LiteralPath $zipOut -File -Filter "$artifactPrefix*windows-*.zip" |
                Select-Object -First 1
            if (-not $zip) {
                throw "electron-builder produced no $artifactPrefix*windows-*.zip"
            }
            Copy-Item -LiteralPath $zip.FullName -Destination $DistDirectory -Force
        }
        catch {
            if ((Test-Path -LiteralPath $buildLog) -and
                (Select-String -LiteralPath $buildLog -Pattern 'unable to verify the first certificate' -Quiet)) {
                throw "electron-builder could not download its NSIS tooling: this machine's TLS chain is not in Node's trust store. Retry once with `$env:NODE_OPTIONS = '--use-system-ca'. Log: $buildLog"
            }
            throw
        }
    }
    finally {
        $env:ELECTRON_BUILDER_7Z_FILTER = $previousFilter
        Remove-Item -Recurse -Force -LiteralPath $zipSrc, $zipOut -ErrorAction SilentlyContinue
    }
}

function Get-WindowsSignatureNote {
    param([Parameter(Mandatory)][string]$InstallerPath)
    $sig = Get-AuthenticodeSignature -LiteralPath $InstallerPath
    $subject = if ($sig.SignerCertificate) { $sig.SignerCertificate.Subject } else { '' }
    if ($sig.Status -eq 'Valid' -and $subject -match 'Certum') {
        return '**Windows** 的窗口、内核与安装器都经 Certum 代码签名证书做了 Authenticode 签名。'
    }
    return '**Windows** 包未签名，SmartScreen 会告警：选「更多信息」，再选「仍要运行」。'
}

function New-ReleaseBody {
    param(
        [Parameter(Mandatory)][string]$NotesText,
        [Parameter(Mandatory)][string]$StageDirectory
    )
    $names = Get-ChildItem -LiteralPath $StageDirectory -File | Select-Object -ExpandProperty Name
    $lines = @()
    $installer = $names | Where-Object { $_ -like '*-installer.exe' } | Select-Object -First 1
    if ($installer) {
        $lines += Get-WindowsSignatureNote (Join-Path $StageDirectory $installer)
    }
    if ($names | Where-Object { $_ -like 'darwin-*.zip' }) {
        $lines += '**macOS** 用 zip 包替换自身 bundle 完成更新，`.dmg` 供拖拽安装。'
    }
    if ($names | Where-Object { $_ -like 'linux-*.deb' -or $_ -like 'linux-*.rpm' -or $_ -like 'linux-*.AppImage' }) {
        $lines += '**Linux** Debian 系从 `.deb` 安装，Fedora 等从 `.rpm` 安装，AppImage 只提供下载。'
    }
    if ($lines.Count -eq 0) {
        return $NotesText.TrimEnd()
    }
    return $NotesText.TrimEnd() + "`n`n---`n`n" + ($lines -join "`n`n")
}

function Get-GitHubHeaders {
    param([Parameter(Mandatory)][string]$Token)
    return @{
        Authorization          = "Bearer $Token"
        Accept                 = 'application/vnd.github+json'
        'X-GitHub-Api-Version' = '2022-11-28'
        'User-Agent'           = 'reasonix-studio-release'
    }
}

function Get-StatusCode {
    param([Parameter(Mandatory)]$ErrorRecord)
    if ($ErrorRecord.Exception.Response) {
        return [int]$ErrorRecord.Exception.Response.StatusCode
    }
    return 0
}

function Publish-Release {
    param(
        [Parameter(Mandatory)][string]$Token,
        [Parameter(Mandatory)][string]$Tag,
        [Parameter(Mandatory)][string]$Title,
        [Parameter(Mandatory)][string]$Body,
        [Parameter(Mandatory)][string]$TargetCommit,
        [Parameter(Mandatory)][string]$StageDirectory
    )
    $headers = Get-GitHubHeaders $Token
    $api = "https://api.github.com/repos/$Repo/releases"
    $existing = $null
    try {
        $existing = Invoke-RestMethod -Uri "$api/tags/$Tag" -Headers $headers
    }
    catch {
        if ((Get-StatusCode $_) -ne 404) {
            throw
        }
    }

    if ($existing) {
        if (-not $Force) {
            throw "release $Tag already exists; pass -Force to replace its notes and re-upload assets"
        }
        $payload = @{
            name        = $Title
            body        = $Body
            prerelease  = [bool]$Prerelease
            make_latest = 'false'
        } | ConvertTo-Json
        $release = Invoke-RestMethod -Method Patch -Uri "$api/$($existing.id)" -Headers $headers `
            -ContentType 'application/json; charset=utf-8' `
            -Body ([Text.Encoding]::UTF8.GetBytes($payload))
        Write-Host "updated release $Tag"
    }
    else {
        $payload = @{
            tag_name         = $Tag
            target_commitish = $TargetCommit
            name             = $Title
            body             = $Body
            draft            = $false
            prerelease       = [bool]$Prerelease
            # Never the repository's latest: the 1.x updaters' last-resort URL
            # is releases/latest/download/latest.json and must keep answering 404.
            make_latest      = 'false'
        } | ConvertTo-Json
        $release = Invoke-RestMethod -Method Post -Uri $api -Headers $headers `
            -ContentType 'application/json; charset=utf-8' `
            -Body ([Text.Encoding]::UTF8.GetBytes($payload))
        Write-Host "created release $Tag"
    }

    $assets = Get-ChildItem -LiteralPath $StageDirectory -File
    foreach ($asset in $assets) {
        $name = [uri]::EscapeDataString($asset.Name)
        $uri = "https://uploads.github.com/repos/$Repo/releases/$($release.id)/assets?name=$name"
        Write-Host ("uploading {0} ({1:N1} MB)" -f $asset.Name, ($asset.Length / 1MB))
        try {
            Invoke-RestMethod -Method Post -Uri $uri -Headers $headers `
                -ContentType 'application/octet-stream' -InFile $asset.FullName | Out-Null
        }
        catch {
            if ((Get-StatusCode $_) -ne 422 -or -not $Force) {
                throw
            }
            $current = Invoke-RestMethod -Uri "$api/$($release.id)" -Headers $headers
            $old = $current.assets | Where-Object { $_.name -eq $asset.Name } | Select-Object -First 1
            if (-not $old) {
                throw
            }
            Invoke-RestMethod -Method Delete -Uri "https://api.github.com/repos/$Repo/releases/assets/$($old.id)" -Headers $headers | Out-Null
            Invoke-RestMethod -Method Post -Uri $uri -Headers $headers `
                -ContentType 'application/octet-stream' -InFile $asset.FullName | Out-Null
        }
    }

    $published = Invoke-RestMethod -Uri "$api/$($release.id)" -Headers $headers
    $onGitHub = @{}
    foreach ($a in $published.assets) { $onGitHub[$a.name] = [int64]$a.size }
    foreach ($asset in $assets) {
        if (-not $onGitHub.ContainsKey($asset.Name)) {
            throw "the release is missing $($asset.Name) after upload"
        }
        if ($onGitHub[$asset.Name] -ne $asset.Length) {
            throw "$($asset.Name) is $($onGitHub[$asset.Name]) bytes on GitHub, $($asset.Length) locally"
        }
    }
    return $published
}

# ------------------------------------------------------------------ checks ---

if ($Version -notmatch '^\d+\.\d+\.\d+(-[0-9A-Za-z][0-9A-Za-z.]*)?$') {
    throw "version must look like 2.62.0 or 2.62.0-rc.1: $Version"
}
$tag = "studio-v$Version"
if (-not $Notes) {
    $Notes = Join-Path $root "release-notes/studio/$Version.md"
}
if (-not (Test-Path -LiteralPath $Notes)) {
    throw "no release notes at $Notes; every Studio release needs user-visible notes"
}
$notesText = Get-Content -LiteralPath $Notes -Raw
if ([string]::IsNullOrWhiteSpace($notesText)) {
    throw "release notes at $Notes are empty"
}

Push-Location -LiteralPath $root
try {
    $localTag = & git tag --list $tag
    if (-not $localTag) {
        throw "tag $tag does not exist; create it on the release commit first: git tag $tag"
    }
    $tagCommit = (& git rev-list -n 1 $tag).Trim()
    $head = (& git rev-parse HEAD).Trim()
    $dirty = & git status --porcelain
    if (-not $AllowUntagged) {
        if ($tagCommit -ne $head) {
            throw "HEAD is not $tag; build and publish from the tagged commit (or pass -AllowUntagged)"
        }
        if ($dirty) {
            throw "the working tree has uncommitted changes; a release must be the tag (or pass -AllowUntagged)"
        }
    }
}
finally {
    Pop-Location
}

# ----------------------------------------------------------------- staging ---

$distPath = if ([IO.Path]::IsPathRooted($Dist)) { $Dist } else { Join-Path $root $Dist }
if (-not (Test-Path -LiteralPath $distPath)) {
    throw "build output not found: $distPath"
}
if ($Publish -and $NoPublish) {
    throw '-Publish and -NoPublish ask for opposite things'
}
if (-not $SkipBuild) {
    # Whatever the previous run left here was built from other sources, and
    # -BuildMissing would find it and sign it instead of building again.
    $stale = @(Get-ChildItem -LiteralPath $distPath -File -Filter "$artifactPrefix*")
    if ($stale.Count -gt 0) {
        $stale | Remove-Item -Force
        Write-Host "removed $($stale.Count) previous release artifact(s) from $distPath"
    }
    $BuildMissing = $true
    Build-AppBundle -Version $Version -Architecture $Arch -DistDirectory $distPath
}
Assert-KernelCatalog -Unpacked (Join-Path $distPath 'win-unpacked') -Version $Version
$stage = Join-Path $distPath 'release'
if (Test-Path -LiteralPath $stage) {
    Get-ChildItem -LiteralPath $stage -File | Remove-Item -Force
}
else {
    New-Item -ItemType Directory -Path $stage | Out-Null
}

$packsInstaller = Get-CandidateArtifacts $distPath | Where-Object { $_.Name -like '*-installer.exe' }
if ($BuildMissing -and -not $packsInstaller) {
    Write-Host "no Windows installer in $distPath; packing it from win-unpacked"
    Build-WindowsPackages -Version $Version -Architecture $Arch -DistDirectory $distPath
}

# Newest wins: an older zip may still sit beside the one just packed, and both
# carry the same release name.
$candidates = Get-CandidateArtifacts $distPath | Sort-Object LastWriteTime
if (-not $candidates) {
    throw "no $artifactPrefix* artifacts in $distPath; build the app first"
}
foreach ($candidate in $candidates) {
    $name = ConvertTo-ReleaseName $candidate.Name
    Copy-Item -LiteralPath $candidate.FullName -Destination (Join-Path $stage $name) -Force
}

$installer = Get-ChildItem -LiteralPath $stage -File -Filter '*-installer.exe' | Select-Object -First 1

$updatable = Get-ChildItem -LiteralPath $stage -File | Where-Object {
    $_.Name -like '*-installer.exe' -or $_.Name -like 'darwin-*.zip' -or
    $_.Name -like 'linux-*.deb' -or $_.Name -like 'linux-*.rpm'
}
if ($installer) {
    # dist is routinely left holding a build of some other version.
    $packaged = $installer.VersionInfo.ProductVersion
    if ($packaged -and -not $packaged.StartsWith(($Version -split '-')[0])) {
        throw "the installer in dist is $packaged, not $Version; build $Version first instead of publishing the old package"
    }
}
if (-not $updatable -and -not $AllowDownloadOnly) {
    throw "the staged set has no artifact a client can update from (an installer, a macOS zip or a Linux package); pass -AllowDownloadOnly to publish a download-only release"
}

# -------------------------------------------------------------------- sign ---

if ($SkipSign) {
    Write-Warning 'skipping signing: the updater refuses unsigned artifacts, so this release cannot be installed'
}
else {
    if ([string]::IsNullOrWhiteSpace($env:MINISIGN_PRIVATE_KEY)) {
        throw 'MINISIGN_PRIVATE_KEY is empty, so nothing can be signed; set it (and MINISIGN_PASSWORD) or pass -SkipSign'
    }
    $toSign = Get-ChildItem -LiteralPath $stage -File |
        Where-Object { -not $_.Name.EndsWith('.minisig') } |
        Select-Object -ExpandProperty FullName
    $desktop = Join-Path $root 'desktop'
    Invoke-Native 'go' (@('run', './cmd/sign', 'sign') + $toSign) $desktop
    foreach ($file in $toSign) {
        Invoke-Native 'go' @('run', './cmd/sign', 'verify', $file) $desktop
    }
    Write-Host "signed and verified $($toSign.Count) artifacts"
}

# ---------------------------------------------------------------- manifest ---

$previousRepo = $env:GITHUB_REPOSITORY
$previousMirror = $env:HAS_R2
$env:GITHUB_REPOSITORY = $Repo
$env:HAS_R2 = 'false'
try {
    Invoke-Native 'go' @('run', './cmd/studio-manifest', $stage, $Version, $tag) (Join-Path $root 'desktop')
}
finally {
    $env:GITHUB_REPOSITORY = $previousRepo
    $env:HAS_R2 = $previousMirror
}
if (-not (Test-Path -LiteralPath (Join-Path $stage 'latest.json'))) {
    throw 'studio-manifest wrote no latest.json'
}

# -------------------------------------------------------------------- plan ---

$body = New-ReleaseBody -NotesText $notesText -StageDirectory $stage
$title = "Reasonix Studio $Version"
$stageFiles = Get-ChildItem -LiteralPath $stage -File | Sort-Object Name

Write-Host ''
Write-Host "release : $tag"
Write-Host "title   : $title"
Write-Host "state   : $(if ($Prerelease) { 'prerelease' } else { 'stable' })"
Write-Host "notes   : $Notes"
Write-Host "stage   : $stage"
foreach ($file in $stageFiles) {
    Write-Host ("  {0,-52} {1,10:N2} MB" -f $file.Name, ($file.Length / 1MB))
}
Write-Host ''
Write-Host $body

$token = "$(if ($env:GH_TOKEN) { $env:GH_TOKEN } else { $env:GITHUB_TOKEN })".Trim()

# The set is signed and staged by now, so the question is the last thing: yes
# uploads, and anything else leaves the release on disk for a later -Publish.
# The token is read first: being asked, saying yes, and only then learning there
# is no token is a worse trade than being told up front.
$shouldPublish = $Publish.IsPresent
if (-not $shouldPublish -and -not $NoPublish) {
    if ([string]::IsNullOrWhiteSpace($token)) {
        Write-Host ''
        Write-Host 'no GH_TOKEN or GITHUB_TOKEN in this shell, so publishing is off; the staged set stays local.'
    }
    elseif ([Environment]::UserInteractive -and -not [Console]::IsInputRedirected) {
        $answer = Read-Host "publish $tag to $Repo now? [y/N]"
        $shouldPublish = $answer.Trim() -match '^(y|yes|是|好|发布)$'
    }
    else {
        Write-Host 'not an interactive console: nothing was uploaded. Pass -Publish to upload.'
    }
}
if (-not $shouldPublish) {
    Write-Host ''
    Write-Host "staged and signed in $stage; nothing was uploaded."
    Write-Host "publish later with: ./scripts/publish-studio.ps1 $Version -SkipBuild -Publish"
    return
}
if ([string]::IsNullOrWhiteSpace($token)) {
    throw 'GH_TOKEN or GITHUB_TOKEN is required to publish'
}

$release = Publish-Release -Token $token -Tag $tag -Title $title -Body $body `
    -TargetCommit $tagCommit -StageDirectory $stage
Write-Host ''
Write-Host "published $($release.html_url)"
Write-Host "$($release.assets.Count) assets; latest.json is served from the release, so no mirror upload was needed"
Write-Host 'detection reads this release immediately; the other platforms have no package until they get one'
