# Builds the portable Windows release zip:
#   proxyctl-windows-amd64-<version>/{proxyctl-desktop.exe, core.lock, core\mihomo.exe,
#   LICENSE.txt, THIRD_PARTY_NOTICE.txt, README-*.txt}  +  SHA256SUMS
# The pinned upstream Mihomo archive is downloaded and verified against
# desktop/windows/mihomo.json and desktop/windows/core.lock; any mismatch aborts.
#
#   .\scripts\package-windows-zip.ps1 -Version 0.1.0-beta.2 -OutDir D:\out
#
# Requires Windows, Go, Node.js with npm. Runs on Windows PowerShell 5.1 and pwsh 7.
# Keep this file ASCII-only: Windows PowerShell 5 misreads UTF-8 without BOM.
param(
    [string]$Version,
    [Parameter(Mandatory)][string]$OutDir,
    [switch]$SkipFrontend
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Set-StrictMode -Version 2
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem

$root = Split-Path -Parent $PSScriptRoot

function Read-Json([string]$path) { Get-Content -LiteralPath $path -Raw -Encoding UTF8 | ConvertFrom-Json }
function Get-Sha256([string]$path) { (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant() }
function Invoke-Native([string]$what, [scriptblock]$cmd) {
    & $cmd
    if ($LASTEXITCODE -ne 0) { throw "$what failed (exit $LASTEXITCODE)" }
}
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
function Write-TextCrlf([string]$src, [string]$dst, [hashtable]$vars) {
    $text = [IO.File]::ReadAllText($src, $utf8NoBom)
    if ($vars) { foreach ($k in $vars.Keys) { $text = $text.Replace('{{' + $k + '}}', $vars[$k]) } }
    if ($text -match '\{\{[A-Z_]+\}\}') { throw "Unfilled placeholder in $src" }
    $text = ($text -replace "`r`n", "`n") -replace "`n", "`r`n"
    [IO.File]::WriteAllText($dst, $text, $utf8NoBom)
}

Push-Location $root
try {
    if (-not $Version) { $Version = (Read-Json 'desktop/wails.json').info.productVersion }
    $Version = $Version.TrimStart('v')
    if ($Version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z][0-9A-Za-z.-]*)?$') { throw "Invalid version '$Version'" }

    $pin = Read-Json 'desktop/windows/mihomo.json'
    $lock = Read-Json 'desktop/windows/core.lock'
    if ($lock.name -ne 'mihomo' -or $lock.version -ne $pin.version -or $lock.platform -ne 'windows-amd64' -or
        $lock.sha256 -notmatch '^[a-f0-9]{64}$' -or $pin.sha256 -notmatch '^[a-f0-9]{64}$' -or
        $pin.archive -notmatch '^[A-Za-z0-9._-]+\.zip$' -or $pin.executable -notmatch '^[A-Za-z0-9._-]+\.exe$') {
        throw 'Missing or inconsistent Windows core pin (desktop/windows/mihomo.json vs core.lock)'
    }
    $readme = @(Get-ChildItem -LiteralPath 'packaging' -File -Filter 'README-*.txt')
    if ($readme.Count -ne 1) { throw 'Expected exactly one packaging/README-*.txt' }

    $name = "proxyctl-windows-amd64-$Version"
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
    $OutDir = (Resolve-Path -LiteralPath $OutDir).Path
    $stage = Join-Path $OutDir $name
    $zipPath = Join-Path $OutDir "$name.zip"
    $work = Join-Path $OutDir 'work'
    foreach ($p in @($stage, $zipPath, $work, (Join-Path $OutDir 'SHA256SUMS'))) {
        if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p -Recurse -Force }
    }
    New-Item -ItemType Directory -Force -Path (Join-Path $stage 'core'), $work | Out-Null

    # 1. Desktop UI, embedded into the Wails assets package.
    if (-not $SkipFrontend) {
        Invoke-Native 'npm ci' { npm.cmd ci --prefix ui/desktop }
        Invoke-Native 'Frontend build' { npm.cmd --prefix ui/desktop run build -- --outDir ../../desktop/frontend/dist --emptyOutDir }
        if ((Get-FileHash 'desktop/frontend/dist/changelog.md').Hash -ne (Get-FileHash 'docs/UI-CHANGELOG.md').Hash) {
            throw 'Embedded changelog differs from source'
        }
    }
    if (-not (Test-Path 'desktop/frontend/dist/assets' -PathType Container)) {
        throw 'desktop/frontend/dist has no built UI; run without -SkipFrontend'
    }

    # 2. Desktop executable, version stamped.
    $exe = Join-Path $stage 'proxyctl-desktop.exe'
    $ldflags = "-s -w -H windowsgui -X github.com/Yang1999222/proxyctl/internal/buildinfo.AppVersion=$Version"
    $savedEnv = @{ CGO_ENABLED = $env:CGO_ENABLED; GOOS = $env:GOOS; GOARCH = $env:GOARCH }
    $env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
    try {
        Invoke-Native 'Desktop build' { go build -trimpath -tags 'wails,desktop,production' -ldflags $ldflags -o $exe ./cmd/proxyctl-desktop }
    } finally {
        foreach ($k in $savedEnv.Keys) { [Environment]::SetEnvironmentVariable($k, $savedEnv[$k]) }
    }
    $exeText = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe))
    if (-not $exeText.Contains($Version)) { throw 'Version stamp missing from executable' }

    # 3. Pinned upstream Mihomo: archive digest, then executable digest and version.
    $url = "https://github.com/MetaCubeX/mihomo/releases/download/$($pin.version)/$($pin.archive)"
    $coreZip = Join-Path $work $pin.archive
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    for ($i = 1; ; $i++) {
        try { Invoke-WebRequest -Uri $url -OutFile $coreZip -UseBasicParsing; break }
        catch { if ($i -ge 3) { throw }; Start-Sleep -Seconds (5 * $i) }
    }
    $got = Get-Sha256 $coreZip
    if ($got -ne $pin.sha256) { throw "Mihomo archive SHA256 mismatch: got $got, pinned $($pin.sha256)" }
    $unz = Join-Path $work 'core'
    [IO.Compression.ZipFile]::ExtractToDirectory($coreZip, $unz)
    $coreExe = @(Get-ChildItem -LiteralPath $unz -Recurse -File)
    if ($coreExe.Count -ne 1 -or $coreExe[0].Name -ne $pin.executable) { throw 'Unexpected Mihomo archive contents' }
    $got = Get-Sha256 $coreExe[0].FullName
    if ($got -ne $lock.sha256) { throw "Mihomo executable SHA256 mismatch: got $got, core.lock $($lock.sha256)" }
    $coreVer = & $coreExe[0].FullName -v
    if ($LASTEXITCODE -ne 0 -or "$coreVer" -notlike "*$($pin.version)*") { throw "Unexpected Mihomo version: $coreVer" }
    Copy-Item -LiteralPath $coreExe[0].FullName -Destination (Join-Path $stage 'core\mihomo.exe')

    # 4. Lock, licenses, quick start.
    Copy-Item -LiteralPath 'desktop/windows/core.lock' -Destination (Join-Path $stage 'core.lock')
    Write-TextCrlf 'LICENSE' (Join-Path $stage 'LICENSE.txt') $null
    Write-TextCrlf 'third_party/NOTICE' (Join-Path $stage 'THIRD_PARTY_NOTICE.txt') $null
    Write-TextCrlf $readme[0].FullName (Join-Path $stage $readme[0].Name) @{
        VERSION = $Version; CORE_VERSION = $pin.version; CORE_SOURCE = $lock.source
    }

    # 5. Zip with forward-slash entries, fixed order and timestamps (commit time).
    $epoch = [long](git log -1 --format=%ct)
    if ($LASTEXITCODE -ne 0) { throw 'git log failed' }
    $stamp = [DateTimeOffset]::FromUnixTimeSeconds($epoch)
    $files = @(Get-ChildItem -LiteralPath $stage -Recurse -File | ForEach-Object {
            $_.FullName.Substring($stage.Length + 1).Replace('\', '/')
        } | Sort-Object -CaseSensitive)
    $fs = [IO.File]::Open($zipPath, [IO.FileMode]::CreateNew)
    try {
        $zip = New-Object IO.Compression.ZipArchive($fs, [IO.Compression.ZipArchiveMode]::Create, $false, [Text.Encoding]::UTF8)
        try {
            foreach ($rel in $files) {
                $entry = $zip.CreateEntry("$name/$rel", [IO.Compression.CompressionLevel]::Optimal)
                $entry.LastWriteTime = $stamp
                $in = [IO.File]::OpenRead((Join-Path $stage $rel))
                $out = $entry.Open()
                try { $in.CopyTo($out) } finally { $out.Dispose(); $in.Dispose() }
            }
        } finally { $zip.Dispose() }
    } finally { $fs.Dispose() }

    # 6. No build-host paths or account names may leak into shipped files. The pinned
    #    upstream core is byte-identical to the official release (its embedded wintun.dll
    #    carries the wintun author's PDB path), so only host-specific strings apply to it.
    $hostLeaks = @('runneradmin')
    $user = [Environment]::UserName
    if ($user.Length -ge 4 -and $user -notmatch '^(runner|admin|administrator|user)$') { $hostLeaks += $user }
    $pathLeaks = @('C:\Users\', 'C:/Users/', '/home/runner/', 'D:\a\', 'D:/a/')
    $zipRead = [IO.Compression.ZipFile]::OpenRead($zipPath)
    try {
        foreach ($entry in $zipRead.Entries) {
            $leaks = $hostLeaks
            if ($entry.FullName -ne "$name/core/mihomo.exe") { $leaks = $hostLeaks + $pathLeaks }
            foreach ($l in $leaks) {
                if ($entry.FullName.IndexOf($l, [StringComparison]::OrdinalIgnoreCase) -ge 0) { throw "Zip entry name leaks '$l': $($entry.FullName)" }
            }
            $ms = New-Object IO.MemoryStream
            $s = $entry.Open()
            try { $s.CopyTo($ms) } finally { $s.Dispose() }
            $bytes = $ms.ToArray()
            $texts = @([Text.Encoding]::GetEncoding(28591).GetString($bytes), [Text.Encoding]::Unicode.GetString($bytes))
            foreach ($l in $leaks) {
                foreach ($t in $texts) {
                    if ($t.IndexOf($l, [StringComparison]::OrdinalIgnoreCase) -ge 0) { throw "$($entry.FullName) contains build-host string '$l'" }
                }
            }
        }
    } finally { $zipRead.Dispose() }

    # 7. Checksums (same layout as earlier releases).
    $sums = @(
        "$(Get-Sha256 $zipPath)  $name.zip",
        "$(Get-Sha256 $exe)  $name/proxyctl-desktop.exe",
        "$(Get-Sha256 (Join-Path $stage 'core\mihomo.exe'))  $name/core/mihomo.exe"
    )
    [IO.File]::WriteAllText((Join-Path $OutDir 'SHA256SUMS'), (($sums -join "`n") + "`n"), $utf8NoBom)
    Remove-Item -LiteralPath $work -Recurse -Force

    Write-Host "Packaged $zipPath"
    $sums | ForEach-Object { Write-Host "  $_" }
} finally {
    Pop-Location
}
