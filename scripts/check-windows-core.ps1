# Verify the upstream archive before unpacking. No release binary is committed.
param([Parameter(Mandatory)][string]$Work)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$pin = Get-Content -LiteralPath "$root/desktop/windows/mihomo.json" -Raw | ConvertFrom-Json
if ($pin.version -ne (Get-Content -LiteralPath "$root/core.lock" -Raw | ConvertFrom-Json).version) {
    throw 'Windows version differs from core.lock'
}
$url = "https://github.com/MetaCubeX/mihomo/releases/download/$($pin.version)/$($pin.archive)"
$zip = Join-Path $Work 'mihomo.zip'
Invoke-WebRequest -Uri $url -OutFile $zip -MaximumRetryCount 2
if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $pin.sha256) { throw 'Wrong Windows archive digest' }
Expand-Archive -LiteralPath $zip -DestinationPath "$Work/verified"
$exe = @(Get-ChildItem -LiteralPath "$Work/verified" -File -Filter '*.exe')
if ($exe.Count -ne 1) { throw 'Expected one core executable' }
$hash = (Get-FileHash -LiteralPath $exe[0].FullName -Algorithm SHA256).Hash.ToLowerInvariant()
$lock = Get-Content -LiteralPath "$root/desktop/windows/core.lock" -Raw | ConvertFrom-Json
if ($exe[0].Name -ne $pin.executable -or $hash -ne $lock.sha256) { throw 'Unexpected Windows core executable' }
Write-Host "Windows core $($exe[0].Name) SHA256 $hash"
$version = & $exe[0].FullName -v
if ($LASTEXITCODE -ne 0 -or "$version" -notlike "*$($pin.version)*") { throw 'Unexpected core version' }
Write-Host $version
