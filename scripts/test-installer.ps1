# Run only on an isolated, disposable hosted Windows runner.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_KIND -ne 'github-hosted') {
    throw 'This installation test requires a GitHub-hosted Windows runner'
}
$dest = Join-Path $env:RUNNER_TEMP ("proxyctl test " + [guid]::NewGuid().ToString('N'))
$setup = (Resolve-Path 'desktop/build/installer/proxyctl-Setup-x64.exe').Path
$log = Join-Path $env:RUNNER_TEMP 'setup.log'
$flags = '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /SP-'
function Invoke-SetupTest([string]$Path, [string]$Options) {
    $process = Start-Process -FilePath $Path -ArgumentList "$flags $Options" -WindowStyle Hidden -PassThru -Wait
    if ($process.ExitCode -ne 0) {
        if (Test-Path -LiteralPath $log) { Get-Content -LiteralPath $log -Tail 20 }
        throw "Setup failed with exit code $($process.ExitCode)"
    }
}
$settings = Join-Path $env:APPDATA 'proxyctl\proxy\sources.json'
if (Test-Path -LiteralPath $settings) { throw 'Unexpected existing user settings' }
Invoke-SetupTest $setup "/DIR=`"$dest`" /TASKS=`"desktopicon,core`" /LOG=`"$log`""
$lock = Get-Content -LiteralPath "$dest/core.lock" -Raw | ConvertFrom-Json
if ((Get-FileHash -LiteralPath "$dest/core/mihomo.exe").Hash -ne $lock.sha256) { throw 'Installed core digest mismatch' }
if ((Get-FileHash -LiteralPath "$dest/proxyctl.exe").Hash -ne (Get-FileHash -LiteralPath 'desktop/build/bin/proxyctl.exe').Hash) { throw 'Installed desktop digest mismatch' }
$link = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'proxyctl.lnk'
if (-not (Test-Path -LiteralPath $link)) { throw 'Missing shortcut' }
$startMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'proxyctl\proxyctl.lnk'
if (-not (Test-Path -LiteralPath $startMenu)) { throw 'Missing Start Menu shortcut' }
New-Item -ItemType Directory -Path (Split-Path -Parent $settings) -Force | Out-Null
Set-Content -LiteralPath $settings -Value 'preserve-on-uninstall'
Invoke-SetupTest "$dest/unins000.exe" ''
if ((Test-Path -LiteralPath $link) -or (Test-Path -LiteralPath $startMenu) -or
    (Test-Path -LiteralPath "$dest/proxyctl.exe") -or
    (Test-Path -LiteralPath "$dest/core/mihomo.exe") -or (Get-Content -LiteralPath $settings) -ne 'preserve-on-uninstall') {
    throw 'Uninstall or preservation check failed'
}
Write-Host 'Installed app, shortcut and verified core. Silent uninstall preserved user settings.'
