# Requires Inno Setup 6.5+ and an existing Windows desktop build.
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $compiler = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
    if (-not (Test-Path -LiteralPath $compiler)) { $compiler = (Get-Command ISCC.exe).Source }
    $version = (Get-Content -Raw desktop/wails.json | ConvertFrom-Json).info.productVersion
    $pin = Get-Content -Raw desktop/windows/mihomo.json | ConvertFrom-Json
    $lock = Get-Content -Raw desktop/windows/core.lock | ConvertFrom-Json
    if ($lock.version -ne $pin.version -or $lock.platform -ne 'windows-amd64' -or
        $lock.sha256 -notmatch '^[a-f0-9]{64}$' -or $pin.sha256 -notmatch '^[a-f0-9]{64}$') {
        throw 'Missing or inconsistent Windows core pin'
    }
    $url = "https://github.com/MetaCubeX/mihomo/releases/download/$($pin.version)/$($pin.archive)"
    & $compiler "/DProductVersion=$version" "/DCoreVersion=$($lock.version)" "/DCoreURL=$url" "/DCoreFile=$($pin.executable)" "/DArchiveSHA=$($pin.sha256)" "/DCoreSHA=$($lock.sha256)" desktop/windows/setup.iss
    if ($LASTEXITCODE -ne 0) { throw 'Installer compilation failed' }
    Get-FileHash -LiteralPath desktop/build/installer/proxyctl-Setup-x64.exe
} finally {
    Pop-Location
}
