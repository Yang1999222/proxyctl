# From PowerShell: .\scripts\build-windows.ps1
# Requires Node.js with npm, Go and a Windows host. Mihomo is installed separately.
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $version = (Get-Content -Raw desktop/wails.json | ConvertFrom-Json).info.productVersion
    if (-not $version) { throw 'Missing Wails product version' }
    npm.cmd ci --prefix ui/desktop
    if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' }

    # Build directly into the same generated directory as sync-wails-ui.sh.
    npm.cmd --prefix ui/desktop run build -- --outDir ../../desktop/frontend/dist --emptyOutDir
    if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed' }
    $dist = 'desktop/frontend/dist'
    if ((Get-FileHash "$dist/changelog.md").Hash -ne (Get-FileHash 'docs/UI-CHANGELOG.md').Hash) {
        throw 'Embedded changelog differs from source'
    }
    if (-not (Test-Path "$dist/index.html" -PathType Leaf)) { throw 'Missing UI entry point' }

    # The main package lives under cmd, not in the Wails assets package.
    $flags = "-H=windowsgui -X github.com/Yang1999222/proxyctl/internal/buildinfo.AppVersion=$version"
    go build -trimpath -tags 'wails,desktop,production' -ldflags $flags -o desktop/build/bin/proxyctl.exe ./cmd/proxyctl-desktop
    if ($LASTEXITCODE -ne 0) { throw 'Desktop build failed' }
    Copy-Item -LiteralPath desktop/windows/core.lock -Destination desktop/build/bin/core.lock
    Get-Item desktop/build/bin/proxyctl.exe
} finally {
    Pop-Location
}
