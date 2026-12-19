<#
.SYNOPSIS
  P8 real-node acceptance kit: exit drift -> circuit break -> confirm-anchor unlock,
  CN veto, unknown-streak break, negative probes and audit report, all inside an
  isolated sandbox under $env:TEMP.

.DESCRIPTION
  Everything runs against a throw-away PROXYCTL_HOME / PROXYCTL_STATE / PROXYCTL_DATA,
  a unique named pipe and a loopback-only `proxyctl serve --api-only` started from a
  sandbox build. The user's real %APPDATA%\proxyctl and %LOCALAPPDATA%\proxyctl are
  never read or written, and the default pipe \\.\pipe\proxyctl-mihomo is never used.

  Nodes are share-link URIs or a single Clash proxy mapping starting with '{' (JSON or YAML
  flow style, imported through POST /api/import/yaml). They come from parameters, environment variables or -PromptNodes. They are
  never written to disk outside the sandbox and are masked in every line of output.
  All IP literals in output are masked to /24 (IPv4) or /48 (IPv6).

  Browser checks (S1/S3 exit country, S2 page load after the break) run inside the launched
  isolated browser over CDP: serve gets PROXYCTL_ACCEPTANCE_BROWSER_CDP=1, so that browser
  opens a random 127.0.0.1 debug port. -NoBrowserCdp falls back to manual (-Interactive) checks.

  See docs/P8-REAL-NODE-ACCEPTANCE.md.

.EXAMPLE
  $env:PROXYCTL_ACCEPT_NODE_A = '<node-uri-country-X>'
  $env:PROXYCTL_ACCEPT_NODE_B = '<node-uri-country-Y>'
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -CountryA XX -CountryB YY

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -SelfTest
#>
[CmdletBinding()]
param(
    [string]$NodeA = $env:PROXYCTL_ACCEPT_NODE_A,
    [string]$NodeB = $env:PROXYCTL_ACCEPT_NODE_B,
    [string]$NodeCN = $env:PROXYCTL_ACCEPT_NODE_CN,
    [string]$NodeUnsupported = $env:PROXYCTL_ACCEPT_NODE_UNSUPPORTED,
    [string]$CountryA,
    [string]$CountryB,
    [switch]$PromptNodes,
    [switch]$SelfTest,
    [string]$CorePath = $env:PROXYCTL_ACCEPT_CORE,
    [string]$ProxyctlExe,
    [ValidateRange(30, 600)][int]$MonitorIntervalSec = 30,
    [ValidateRange(3, 30)][int]$ProbeTimeoutSec = 10,
    [switch]$SkipBrowserLaunch,
    [switch]$Interactive,
    [switch]$NoBrowserCdp,
    [switch]$NoInjectFallback,
    [switch]$SkipSupervisorWait,
    [switch]$SkipNegativeProbes,
    [string]$OutDir
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$RepoRoot = Split-Path -Parent $PSScriptRoot
$RunToken = 'proxyctl-p8acc-' + ([guid]::NewGuid().ToString('N').Substring(0, 10))
$Sandbox = Join-Path $env:TEMP $RunToken
$PipeName = $RunToken
$PipePath = '\\.\pipe\' + $PipeName
if (-not $OutDir) {
    $OutDir = Join-Path $env:TEMP ('proxyctl-p8-accept-report-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
}

$script:Secrets = New-Object System.Collections.Generic.List[string]
$script:LeakChecks = New-Object System.Collections.Generic.List[string]
$script:SensitiveIPs = New-Object System.Collections.Generic.List[string]
$script:Results = New-Object System.Collections.Generic.List[object]
$script:LogFile = $null
$script:ApiBase = $null
$script:ServeToken = $null
$script:ServeProc = $null
$script:ProfileIds = New-Object System.Collections.Generic.List[string]
$script:SavedEnv = @{}
$script:ExitCode = 0
$script:CoreStarted = $false
$script:PathMasks = @()
foreach ($pm in @(@($env:TEMP, '%TEMP%'), @($env:LOCALAPPDATA, '%LOCALAPPDATA%'), @($env:APPDATA, '%APPDATA%'), @($env:USERPROFILE, '%USERPROFILE%'))) {
    if ($pm[0]) {
        $script:PathMasks += , @($pm[0], $pm[1])
        try {
            $long = (Get-Item -LiteralPath $pm[0] -ErrorAction Stop).FullName
            if ($long -ne $pm[0]) { $script:PathMasks += , @($long, $pm[1]) }
        } catch { }
    }
}

# ---------------------------------------------------------------- redaction

function Add-Secret([string]$Value, [switch]$DisplayOnly) {
    # DisplayOnly values are masked in output but are not credentials the product must hide.
    if ([string]::IsNullOrWhiteSpace($Value)) { return }
    $v = $Value.Trim()
    if ($v.Length -lt 3) { return }
    if ($v -match '^(127\.0\.0\.1|localhost|true|false|auto|none)$') { return }
    if (-not $script:Secrets.Contains($v)) { $script:Secrets.Add($v) }
    if (-not $DisplayOnly -and -not $script:LeakChecks.Contains($v)) { $script:LeakChecks.Add($v) }
    $enc = [Uri]::EscapeDataString($v)
    if ($enc -ne $v -and -not $script:Secrets.Contains($enc)) { $script:Secrets.Add($enc) }
}

function Add-SensitiveIP([string]$Ip) {
    if ([string]::IsNullOrWhiteSpace($Ip)) { return }
    if (-not $script:SensitiveIPs.Contains($Ip.Trim())) { $script:SensitiveIPs.Add($Ip.Trim()) }
}

function Hide-IP([string]$Raw) {
    $addr = $null
    if (-not [Net.IPAddress]::TryParse($Raw, [ref]$addr)) { return $Raw }
    if ([Net.IPAddress]::IsLoopback($addr)) { return $Raw }
    $b = $addr.GetAddressBytes()
    if ($addr.AddressFamily -eq [Net.Sockets.AddressFamily]::InterNetwork) {
        return ('{0}.{1}.{2}.0/24' -f $b[0], $b[1], $b[2])
    }
    if ($addr.IsIPv4MappedToIPv6) {
        $v4 = $addr.MapToIPv4().GetAddressBytes()
        return ('{0}.{1}.{2}.0/24' -f $v4[0], $v4[1], $v4[2])
    }
    return ('{0:x}:{1:x}:{2:x}::/48' -f (($b[0] * 256) + $b[1]), (($b[2] * 256) + $b[3]), (($b[4] * 256) + $b[5]))
}

$script:IPv4Evaluator = [Text.RegularExpressions.MatchEvaluator] { param($m) Hide-IP $m.Value }
$script:IPv6Evaluator = [Text.RegularExpressions.MatchEvaluator] {
    param($m)
    $v = $m.Value
    if ($v -notmatch '::' -and ($v.Split(':').Count -lt 8)) { return $v }
    $addr = $null
    if (-not [Net.IPAddress]::TryParse($v, [ref]$addr)) { return $v }
    if ($addr.AddressFamily -ne [Net.Sockets.AddressFamily]::InterNetworkV6) { return $v }
    return (Hide-IP $v)
}

function Protect-Text([string]$Text) {
    if ([string]::IsNullOrEmpty($Text)) { return $Text }
    $t = $Text
    foreach ($s in ($script:Secrets | Sort-Object Length -Descending)) {
        $t = $t.Replace($s, '***')
    }
    foreach ($pair in $script:PathMasks) {
        $t = [regex]::Replace($t, [regex]::Escape($pair[0]), $pair[1].Replace('$', '$$'), 'IgnoreCase')
    }
    $t = [regex]::Replace($t, '(?i)::ffff:((?:\d{1,3}\.){3}\d{1,3})', '$1')
    $t = [regex]::Replace($t, '(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])(?!(?<=\.0)/24\b)', $script:IPv4Evaluator)
    $t = [regex]::Replace($t, '(?i)(?<![0-9a-f:])(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}(?![0-9a-f:.])(?!(?<=::)/48\b)', $script:IPv6Evaluator)
    return $t
}

function Test-NodeIsMapping([string]$Node) {
    return (-not [string]::IsNullOrWhiteSpace($Node)) -and $Node.TrimStart().StartsWith('{')
}

function Register-NodeMappingSecrets([string]$Node) {
    # Clash proxy mapping in JSON or YAML flow style: {name: x, type: vless, server: ...}
    Add-Secret $Node
    $re = '(?i)["'']?\b(name|server|servername|sni|host|uuid|password|username|public-key|short-id|path|peer|obfs-host)\b["'']?\s*:\s*(?:"([^"]*)"|''([^'']*)''|([^,}\s]+))'
    foreach ($m in [regex]::Matches($Node, $re)) {
        $v = $m.Groups[2].Value + $m.Groups[3].Value + $m.Groups[4].Value
        Add-Secret $v
        if ($m.Groups[1].Value -ieq 'server') { Add-SensitiveIP $v }
    }
}

function Register-NodeUriSecrets([string]$Uri) {
    if ([string]::IsNullOrWhiteSpace($Uri)) { return }
    if (Test-NodeIsMapping $Uri) { Register-NodeMappingSecrets $Uri; return }
    Add-Secret $Uri
    $m = [regex]::Match($Uri, '^(?i)[a-z0-9+.-]+://(.*)$')
    if (-not $m.Success) { return }
    $rest = $m.Groups[1].Value
    Add-Secret $rest
    if ($Uri -match '^(?i)vmess://') {
        try {
            $b64 = $rest.Split('#')[0].Trim()
            $pad = (4 - ($b64.Length % 4)) % 4
            $json = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64 + ('=' * $pad)))
            $o = $json | ConvertFrom-Json
            foreach ($k in 'add', 'id', 'host', 'sni', 'ps') { if ($o.$k) { Add-Secret ([string]$o.$k) } }
        } catch { }
        return
    }
    $noFrag = $rest.Split('#')[0]
    $frag = ''
    if ($rest.Contains('#')) { $frag = [Uri]::UnescapeDataString($rest.Substring($rest.IndexOf('#') + 1)) }
    Add-Secret $frag
    $at = $noFrag.LastIndexOf('@')
    $hostPart = $noFrag
    if ($at -ge 0) {
        $userinfo = $noFrag.Substring(0, $at)
        Add-Secret $userinfo
        foreach ($piece in $userinfo.Split(':')) { Add-Secret $piece; Add-Secret ([Uri]::UnescapeDataString($piece)) }
        $ui = [Uri]::UnescapeDataString($userinfo).Replace('-', '+').Replace('_', '/')
        if ($ui -match '^[A-Za-z0-9+/=]+$') {
            try {
                $padded = $ui.TrimEnd('=') + ('=' * ((4 - ($ui.TrimEnd('=').Length % 4)) % 4))
                $decoded = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($padded))
                Add-Secret $decoded
                foreach ($piece in $decoded.Split(':')) { Add-Secret $piece }
            } catch { }
        }
        $hostPart = $noFrag.Substring($at + 1)
    }
    $hostPart = $hostPart.Split('/?'.ToCharArray())[0]
    $hm = [regex]::Match($hostPart, '^\[([^\]]+)\]|^([^:]+)')
    if ($hm.Success) {
        $h = if ($hm.Groups[1].Success) { $hm.Groups[1].Value } else { $hm.Groups[2].Value }
        Add-Secret $h
        Add-SensitiveIP $h
    }
    foreach ($q in [regex]::Matches($noFrag, '(?i)(?:sni|host|peer|servername|obfs-host|password|pbk|sid|uuid)=([^&#]+)')) {
        Add-Secret ([Uri]::UnescapeDataString($q.Groups[1].Value))
    }
}

function Register-NodeConfigSecrets($Node) {
    if ($null -eq $Node) { return }
    if ($Node.name) { Add-Secret ([string]$Node.name) }
    $walk = {
        param($obj, $walker)
        if ($null -eq $obj) { return }
        foreach ($p in $obj.PSObject.Properties) {
            $v = $p.Value
            if ($v -is [string]) {
                if ($p.Name -match '^(?i)(server|servername|sni|host|peer|obfs-host|username|uuid|public-key|short-id)$') {
                    Add-Secret $v
                    if ($p.Name -eq 'server') { Add-SensitiveIP $v }
                }
            } elseif ($v -is [System.Management.Automation.PSCustomObject]) {
                & $walker $v $walker
            }
        }
    }
    & $walk $Node.config $walk
}

# ---------------------------------------------------------------- logging

function Write-Log([string]$Message) {
    $line = Protect-Text $Message
    Write-Host $line
    if ($script:LogFile) { Add-Content -LiteralPath $script:LogFile -Value $line -Encoding UTF8 }
}

function Add-Result([string]$Id, [string]$Status, [string]$Evidence) {
    $ev = Protect-Text $Evidence
    $script:Results.Add([pscustomobject]@{ Id = $Id; Status = $Status; Evidence = $ev })
    if ($Status -eq 'FAIL') { $script:ExitCode = 1 }
    $color = switch ($Status) { 'PASS' { 'Green' } 'FAIL' { 'Red' } 'MANUAL' { 'Yellow' } 'SKIP' { 'DarkGray' } default { 'Cyan' } }
    $line = '[{0,-6}] {1} :: {2}' -f $Status, $Id, $ev
    Write-Host $line -ForegroundColor $color
    if ($script:LogFile) { Add-Content -LiteralPath $script:LogFile -Value $line -Encoding UTF8 }
}

function Assert-That([string]$Id, [bool]$Condition, [string]$Evidence) {
    if ($Condition) { Add-Result $Id 'PASS' $Evidence } else { Add-Result $Id 'FAIL' $Evidence }
    return $Condition
}

function Write-Section([string]$Title) {
    Write-Log ''
    Write-Log ('=== ' + $Title + ' ===')
}

function Confirm-Manual([string]$Id, [string]$Question) {
    if (-not $Interactive) {
        Add-Result $Id 'MANUAL' ($Question + ' (re-run with -Interactive to record an answer)')
        return
    }
    $ans = Read-Host ($Question + ' [y/N]')
    if ($ans -match '^(?i)y') { Add-Result $Id 'PASS' ('operator confirmed: ' + $Question) }
    else { Add-Result $Id 'FAIL' ('operator did not confirm: ' + $Question) }
}

# ---------------------------------------------------------------- process / http helpers

function Join-NativeArgs([string[]]$ArgList) {
    $quoted = foreach ($a in $ArgList) {
        if ($a -eq '') { '""' }
        elseif ($a -match '[\s"]') { '"' + ($a -replace '"', '\"') + '"' }
        else { $a }
    }
    return ($quoted -join ' ')
}

function Invoke-Native([string]$File, [string[]]$ArgList, [string]$WorkingDirectory = $Sandbox, [int]$TimeoutSec = 600) {
    $psi = New-Object Diagnostics.ProcessStartInfo
    $psi.FileName = $File
    $psi.Arguments = Join-NativeArgs $ArgList
    $psi.WorkingDirectory = $WorkingDirectory
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $p = [Diagnostics.Process]::Start($psi)
    $so = $p.StandardOutput.ReadToEndAsync()
    $se = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit($TimeoutSec * 1000)) {
        try { $p.Kill() } catch { }
        return [pscustomobject]@{ ExitCode = -1; Output = 'timeout' }
    }
    $p.WaitForExit()
    return [pscustomobject]@{ ExitCode = $p.ExitCode; Output = ($so.Result + $se.Result).Trim() }
}

# WMI/CIM (Get-CimInstance, Get-NetTCPConnection) is not used anywhere: a stuck WMI
# service blocks those calls with no timeout. iphlpapi/ntdll are queried directly instead.
$script:NativeOk = $false
$script:NativeError = ''
try {
    if (-not ('P8Acc.Native' -as [type])) {
        Add-Type -ErrorAction Stop -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Net;
using System.Runtime.InteropServices;
namespace P8Acc {
public class Listener { public string Address; public int Port; public int Pid; }
public static class Native {
    [DllImport("iphlpapi.dll")]
    static extern uint GetExtendedTcpTable(IntPtr table, ref int size, bool sort, int af, int cls, uint reserved);
    [DllImport("ntdll.dll")]
    static extern int NtQueryInformationProcess(IntPtr h, int cls, IntPtr buf, int len, out int ret);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern IntPtr OpenProcess(uint access, bool inherit, int pid);
    [DllImport("kernel32.dll")]
    static extern bool CloseHandle(IntPtr h);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)]
    static extern bool QueryFullProcessImageName(IntPtr h, int flags, System.Text.StringBuilder name, ref int size);
    const uint QueryLimited = 0x1000;

    static int Port(uint raw) { return (int)(((raw & 0xFF) << 8) | ((raw >> 8) & 0xFF)); }

    public static List<Listener> TcpListeners() {
        List<Listener> res = new List<Listener>();
        foreach (int af in new int[] { 2, 23 }) {
            int size = 0;
            GetExtendedTcpTable(IntPtr.Zero, ref size, false, af, 3, 0);
            IntPtr buf = Marshal.AllocHGlobal(size);
            try {
                uint rc = GetExtendedTcpTable(buf, ref size, false, af, 3, 0);
                if (rc != 0) { throw new InvalidOperationException("GetExtendedTcpTable rc=" + rc); }
                int n = Marshal.ReadInt32(buf);
                int rowSize = af == 2 ? 24 : 56;
                for (int i = 0; i < n; i++) {
                    IntPtr row = new IntPtr(buf.ToInt64() + 4 + (long)i * rowSize);
                    Listener l = new Listener();
                    if (af == 2) {
                        l.Address = new IPAddress(BitConverter.GetBytes((uint)Marshal.ReadInt32(row, 4))).ToString();
                        l.Port = Port((uint)Marshal.ReadInt32(row, 8));
                        l.Pid = Marshal.ReadInt32(row, 20);
                    } else {
                        byte[] a = new byte[16];
                        Marshal.Copy(row, a, 0, 16);
                        l.Address = new IPAddress(a).ToString();
                        l.Port = Port((uint)Marshal.ReadInt32(row, 20));
                        l.Pid = Marshal.ReadInt32(row, 52);
                    }
                    res.Add(l);
                }
            } finally { Marshal.FreeHGlobal(buf); }
        }
        return res;
    }

    public static string ImagePath(int pid) {
        IntPtr h = OpenProcess(QueryLimited, false, pid);
        if (h == IntPtr.Zero) { return null; }
        try {
            System.Text.StringBuilder sb = new System.Text.StringBuilder(1024);
            int size = sb.Capacity;
            return QueryFullProcessImageName(h, 0, sb, ref size) ? sb.ToString() : null;
        } finally { CloseHandle(h); }
    }

    public static string CommandLine(int pid) {
        IntPtr h = OpenProcess(QueryLimited, false, pid);
        if (h == IntPtr.Zero) { return null; }
        try {
            int len;
            NtQueryInformationProcess(h, 60, IntPtr.Zero, 0, out len);
            if (len <= 0) { return null; }
            IntPtr buf = Marshal.AllocHGlobal(len);
            try {
                if (NtQueryInformationProcess(h, 60, buf, len, out len) != 0) { return null; }
                int chars = (ushort)Marshal.ReadInt16(buf) / 2;
                IntPtr str = Marshal.ReadIntPtr(buf, IntPtr.Size);
                return str == IntPtr.Zero ? null : Marshal.PtrToStringUni(str, chars);
            } finally { Marshal.FreeHGlobal(buf); }
        } finally { CloseHandle(h); }
    }
}
}
'@
    }
    $script:NativeOk = $true
} catch {
    $script:NativeError = $_.Exception.Message
}

# Returns @{ Method; Rows = @(@{Address;Port;Pid}) } or Rows = $null when no method works.
function Get-TcpListeners {
    if ($script:NativeOk) {
        try {
            $rows = @([P8Acc.Native]::TcpListeners() | ForEach-Object { [pscustomobject]@{ Address = $_.Address; Port = $_.Port; Pid = $_.Pid } })
            return [pscustomobject]@{ Method = 'iphlpapi'; Rows = $rows }
        } catch { $script:NativeError = $_.Exception.Message }
    }
    $netstat = Join-Path $env:SystemRoot 'System32\NETSTAT.EXE'
    $ns = Invoke-Native $netstat @('-ano', '-p', 'TCP') $env:TEMP 20
    $ns6 = Invoke-Native $netstat @('-ano', '-p', 'TCPv6') $env:TEMP 20
    if ($ns.ExitCode -ne 0 -or $ns6.ExitCode -ne 0) {
        return [pscustomobject]@{ Method = 'none (iphlpapi: ' + $script:NativeError + '; netstat exit ' + $ns.ExitCode + '/' + $ns6.ExitCode + ')'; Rows = $null }
    }
    $rows = @()
    foreach ($line in (($ns.Output + "`n" + $ns6.Output) -split "`r?`n")) {
        $t = @($line.Trim() -split '\s+')
        if ($t.Count -lt 4 -or $t[0] -notmatch '^TCP') { continue }
        # State text is localized; a listener is the row whose foreign endpoint is the wildcard.
        if ($t[2] -notmatch '^(0\.0\.0\.0|\[::\]):0$') { continue }
        $m = [regex]::Match($t[1], '^\[?(.+?)\]?:(\d+)$')
        if (-not $m.Success) { continue }
        $addr = $m.Groups[1].Value -replace '%\d+$', ''
        $rows += [pscustomobject]@{ Address = $addr; Port = [int]$m.Groups[2].Value; Pid = [int]$t[$t.Count - 1] }
    }
    return [pscustomobject]@{ Method = 'netstat'; Rows = $rows }
}

function Get-InnerWebException($Err) {
    $ex = $Err
    while ($null -ne $ex -and -not ($ex -is [Net.WebException])) { $ex = $ex.InnerException }
    return $ex
}

function Invoke-Api([string]$Method, [string]$Path, $Body = $null, [int]$TimeoutSec = 60) {
    $req = [Net.HttpWebRequest]::Create($script:ApiBase + $Path)
    $req.Method = $Method
    $req.Proxy = $null
    $req.KeepAlive = $false
    $req.Timeout = $TimeoutSec * 1000
    $req.ReadWriteTimeout = $TimeoutSec * 1000
    $req.Accept = 'application/json'
    $req.Headers.Add('Authorization', 'Bearer ' + $script:ServeToken)
    if ($null -ne $Body) {
        $json = if ($Body -is [string]) { $Body } else { $Body | ConvertTo-Json -Depth 10 -Compress }
        $bytes = [Text.Encoding]::UTF8.GetBytes($json)
        $req.ContentType = 'application/json'
        $req.ContentLength = $bytes.Length
        $rs = $req.GetRequestStream()
        $rs.Write($bytes, 0, $bytes.Length)
        $rs.Close()
    } elseif ($Method -ne 'GET') {
        $req.ContentLength = 0
    }
    $resp = $null
    try {
        $resp = $req.GetResponse()
    } catch {
        $we = Get-InnerWebException $_.Exception
        if ($null -ne $we -and $null -ne $we.Response) { $resp = $we.Response }
        else { return [pscustomobject]@{ Status = 0; Json = $null; Text = ''; Error = $_.Exception.Message } }
    }
    $status = [int]$resp.StatusCode
    $sr = New-Object IO.StreamReader($resp.GetResponseStream(), [Text.Encoding]::UTF8)
    $text = $sr.ReadToEnd()
    $sr.Close()
    $resp.Close()
    $obj = $null
    if ($text) { try { $obj = $text | ConvertFrom-Json } catch { } }
    $err = ''
    if ($obj -and $obj.error) { $err = [string]$obj.error }
    return [pscustomobject]@{ Status = $status; Json = $obj; Text = $text; Error = $err }
}

function Get-FreePort {
    $l = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback, 0)
    $l.Start()
    $port = $l.LocalEndpoint.Port
    $l.Stop()
    return $port
}

function Invoke-ProxiedTrace([int]$Port, [string]$User, [string]$Pass, [int]$TimeoutSec = 20) {
    # HTTPS GET through the profile listener; success proves the chain carries traffic.
    $req = [Net.HttpWebRequest]::Create('https://www.cloudflare.com/cdn-cgi/trace')
    $wp = New-Object Net.WebProxy(('http://127.0.0.1:{0}' -f $Port))
    $wp.Credentials = New-Object Net.NetworkCredential($User, $Pass)
    $req.Proxy = $wp
    $req.KeepAlive = $false
    $req.Timeout = $TimeoutSec * 1000
    $req.ReadWriteTimeout = $TimeoutSec * 1000
    $req.UserAgent = 'proxyctl-acceptance-kit'
    try {
        $resp = $req.GetResponse()
        $sr = New-Object IO.StreamReader($resp.GetResponseStream())
        $body = $sr.ReadToEnd()
        $sr.Close()
        $resp.Close()
        $ip = ''; $loc = ''
        foreach ($line in ($body -split "`n")) {
            if ($line -match '^ip=(.+)$') { $ip = $Matches[1].Trim() }
            if ($line -match '^loc=(.+)$') { $loc = $Matches[1].Trim().ToUpperInvariant() }
        }
        Add-SensitiveIP $ip
        return [pscustomobject]@{ OK = $true; Ip = $ip; Loc = $loc; Error = '' }
    } catch {
        $msg = $_.Exception.Message
        $we = Get-InnerWebException $_.Exception
        if ($null -ne $we) { $msg = $we.Status.ToString() + ': ' + $we.Message }
        return [pscustomobject]@{ OK = $false; Ip = ''; Loc = ''; Error = $msg }
    }
}

function Invoke-RawConnect([string]$HostPort, [string]$AuthHeader, [int]$TimeoutMs = 8000) {
    # Returns the first status line of a CONNECT through 127.0.0.1:<port>, or 'closed'/'error'.
    $parts = $HostPort.Split(':')
    $client = New-Object Net.Sockets.TcpClient
    try {
        $iar = $client.BeginConnect($parts[0], [int]$parts[1], $null, $null)
        if (-not $iar.AsyncWaitHandle.WaitOne($TimeoutMs)) { return 'connect-timeout' }
        $client.EndConnect($iar)
        $stream = $client.GetStream()
        $stream.ReadTimeout = $TimeoutMs
        $req = "CONNECT www.cloudflare.com:443 HTTP/1.1`r`nHost: www.cloudflare.com:443`r`n"
        if ($AuthHeader) { $req += 'Proxy-Authorization: ' + $AuthHeader + "`r`n" }
        $req += "`r`n"
        $bytes = [Text.Encoding]::ASCII.GetBytes($req)
        $stream.Write($bytes, 0, $bytes.Length)
        $buf = New-Object byte[] 512
        $n = $stream.Read($buf, 0, $buf.Length)
        if ($n -le 0) { return 'closed' }
        $text = [Text.Encoding]::ASCII.GetString($buf, 0, $n)
        return ($text -split "`r`n")[0]
    } catch {
        return 'closed-or-error'
    } finally {
        $client.Close()
    }
}

# ---------------------------------------------------------------- in-browser checks (CDP)

# serve runs with PROXYCTL_ACCEPTANCE_BROWSER_CDP=1, so the isolated browser it launches adds
# --remote-debugging-port=0: Chromium picks a random 127.0.0.1 port and writes it to
# <user-data-dir>\DevToolsActivePort. Every page load below goes through the browser's own
# proxy path (bridge -> profile listener -> chain), exactly like a user's tab.

function Get-DevToolsPortFile([string]$ProfileId) {
    return (Join-Path $script:StateDir ('profiles\' + $ProfileId + '\browser\DevToolsActivePort'))
}

function Clear-DevToolsPortFile([string]$ProfileId) {
    $f = Get-DevToolsPortFile $ProfileId
    if (Test-Path -LiteralPath $f) { Remove-Item -LiteralPath $f -Force -ErrorAction SilentlyContinue }
}

function Get-BrowserCdpEndpoint([string]$ProfileId, [int]$WaitSec = 30) {
    $f = Get-DevToolsPortFile $ProfileId
    $deadline = (Get-Date).AddSeconds($WaitSec)
    while ((Get-Date) -lt $deadline) {
        if (Test-Path -LiteralPath $f) {
            try {
                $lines = @([IO.File]::ReadAllLines($f) | Where-Object { $_.Trim() -ne '' })
                $port = 0
                if ($lines.Count -ge 2 -and [int]::TryParse($lines[0].Trim(), [ref]$port) -and $port -gt 0 -and $lines[1].StartsWith('/devtools/browser/')) {
                    return [pscustomobject]@{ Port = $port; Url = ('ws://127.0.0.1:{0}{1}' -f $port, $lines[1].Trim()) }
                }
            } catch { }
        }
        Start-Sleep -Milliseconds 500
    }
    return $null
}

function Test-CdpEndpoint([string]$Id, [string]$ProfileId) {
    # Returns the endpoint only when the debug port listens on 127.0.0.1 and nowhere else.
    $ep = Get-BrowserCdpEndpoint $ProfileId
    if ($null -eq $ep) {
        Add-Result ($Id + '.cdp_endpoint') 'FAIL' 'DevToolsActivePort not written by the launched browser within 30s'
        return $null
    }
    $tbl = Get-TcpListeners
    if ($null -eq $tbl.Rows) {
        Add-Result ($Id + '.cdp_endpoint') 'FAIL' ('UNVERIFIED (fail-closed): no TCP listener table, method=' + $tbl.Method)
        return $null
    }
    $rows = @($tbl.Rows | Where-Object { [int]$_.Port -eq $ep.Port })
    $bad = @($rows | Where-Object { $_.Address -ne '127.0.0.1' } | ForEach-Object { '{0}:{1}' -f $_.Address, $_.Port })
    $ok = $rows.Count -gt 0 -and $bad.Count -eq 0
    [void](Assert-That ($Id + '.cdp_endpoint') $ok ('browser debug port listening=' + (($rows | ForEach-Object { $_.Address }) -join ',') + ' non-loopback=' + ($bad -join ',') + ' method=' + $tbl.Method))
    if ($ok) { return $ep }
    return $null
}

function Receive-CdpMessage($Ws, [DateTime]$Deadline) {
    $buf = New-Object byte[] 65536
    $seg = [ArraySegment[byte]]::new($buf)
    $ms = New-Object IO.MemoryStream
    do {
        $left = [int]($Deadline - (Get-Date)).TotalMilliseconds
        if ($left -le 0) { throw 'cdp receive timeout' }
        $t = $Ws.ReceiveAsync($seg, [Threading.CancellationToken]::None)
        if (-not $t.Wait($left)) { throw 'cdp receive timeout' }
        $r = $t.Result
        if ($r.MessageType -eq [Net.WebSockets.WebSocketMessageType]::Close) { throw 'cdp socket closed' }
        $ms.Write($buf, 0, $r.Count)
    } until ($r.EndOfMessage)
    return [Text.Encoding]::UTF8.GetString($ms.ToArray())
}

function Invoke-CdpCommand($Cdp, [string]$Method, $Params, [string]$SessionId = '', [int]$TimeoutSec = 30) {
    $Cdp.NextId++
    $id = $Cdp.NextId
    $msg = [ordered]@{ id = $id; method = $Method; params = $Params }
    if ($SessionId) { $msg.sessionId = $SessionId }
    $bytes = [Text.Encoding]::UTF8.GetBytes(($msg | ConvertTo-Json -Depth 8 -Compress))
    $send = $Cdp.Ws.SendAsync([ArraySegment[byte]]::new($bytes), [Net.WebSockets.WebSocketMessageType]::Text, $true, [Threading.CancellationToken]::None)
    if (-not $send.Wait(10000)) { throw 'cdp send timeout' }
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ($true) {
        $obj = (Receive-CdpMessage $Cdp.Ws $deadline) | ConvertFrom-Json
        if ($obj.id -eq $id) {
            if ($obj.error) { throw ('cdp ' + $Method + ' error: ' + $obj.error.message) }
            return $obj.result
        }
    }
}

function Invoke-BrowserTrace($Endpoint, [int]$TimeoutSec = 30) {
    # Opens a new tab in the isolated browser, navigates it to the Cloudflare trace page and
    # reads loc= from the rendered body. Only the country code leaves this function.
    $ws = New-Object Net.WebSockets.ClientWebSocket
    $cdp = @{ Ws = $ws; NextId = 0 }
    $targetId = $null
    $navigated = $false
    try {
        try { $ws.Options.Proxy = $null } catch { }
        $c = $ws.ConnectAsync([Uri]$Endpoint.Url, [Threading.CancellationToken]::None)
        if (-not $c.Wait(10000)) { throw 'cdp connect timeout' }
        $targetId = (Invoke-CdpCommand $cdp 'Target.createTarget' @{ url = 'about:blank' }).targetId
        $session = (Invoke-CdpCommand $cdp 'Target.attachToTarget' @{ targetId = $targetId; flatten = $true }).sessionId
        $url = 'https://www.cloudflare.com/cdn-cgi/trace?acc=' + [guid]::NewGuid().ToString('N').Substring(0, 8)
        $nav = Invoke-CdpCommand $cdp 'Page.navigate' @{ url = $url } $session $TimeoutSec
        $navigated = $true
        if ($nav.errorText) { return [pscustomobject]@{ OK = $false; Navigated = $true; Loc = ''; Error = ('navigation failed: ' + ($nav.errorText -replace '^net::', '')) } }
        $expr = "(function(){ if (document.readyState !== 'complete') { return null; } return document.body ? document.body.innerText : ''; })()"
        $deadline = (Get-Date).AddSeconds($TimeoutSec)
        $body = $null
        while ((Get-Date) -lt $deadline) {
            $ev = Invoke-CdpCommand $cdp 'Runtime.evaluate' @{ expression = $expr; returnByValue = $true } $session 10
            if ($null -ne $ev.result.value) { $body = [string]$ev.result.value; break }
            Start-Sleep -Milliseconds 500
        }
        if ($null -eq $body) { return [pscustomobject]@{ OK = $false; Navigated = $true; Loc = ''; Error = 'page did not finish loading' } }
        $loc = ''; $ip = ''
        foreach ($line in ($body -split "`n")) {
            if ($line -match '^ip=(.+)$') { $ip = $Matches[1].Trim() }
            if ($line -match '^loc=(.+)$') { $loc = $Matches[1].Trim().ToUpperInvariant() }
        }
        Add-SensitiveIP $ip
        if (-not $loc) { return [pscustomobject]@{ OK = $false; Navigated = $true; Loc = ''; Error = 'page loaded without a trace body (error page)' } }
        return [pscustomobject]@{ OK = $true; Navigated = $true; Loc = $loc; Error = '' }
    } catch {
        return [pscustomobject]@{ OK = $false; Navigated = $navigated; Loc = ''; Error = ('cdp: ' + $_.Exception.Message) }
    } finally {
        if ($targetId -and $ws.State -eq [Net.WebSockets.WebSocketState]::Open) {
            try { [void](Invoke-CdpCommand $cdp 'Target.closeTarget' @{ targetId = $targetId } '' 5) } catch { }
        }
        try { $ws.Abort() } catch { }
        $ws.Dispose()
    }
}

function Test-BrowserExit([string]$Id, [string]$ProfileId, [string]$Expected, [string]$ListenerLoc) {
    if ($NoBrowserCdp) {
        Confirm-Manual ($Id + '.browser_exit') ('In the launched browser, does https://www.cloudflare.com/cdn-cgi/trace show loc=' + $Expected + '?')
        return
    }
    $ep = Test-CdpEndpoint $Id $ProfileId
    if ($null -eq $ep) {
        Add-Result ($Id + '.browser_exit') 'FAIL' 'no loopback CDP endpoint; cannot verify the exit from inside the browser'
        return
    }
    $t = Invoke-BrowserTrace $ep
    $okLoc = $t.OK -and ($t.Loc -eq $Expected -or ($ListenerLoc -and $t.Loc -eq $ListenerLoc))
    $note = ''
    if ($t.OK -and $t.Loc -ne $Expected -and $okLoc) { $note = ' (matches cloudflare loc of the listener trace; gate geo database says ' + $Expected + ')' }
    [void](Assert-That ($Id + '.browser_exit') $okLoc ('in-browser trace ok=' + $t.OK + ' loc=' + $t.Loc + ' expected=' + $Expected + $note + ' ' + $t.Error))
}

function Test-BrowserBlocked([string]$Id, [string]$ProfileId) {
    $ep = Get-BrowserCdpEndpoint $ProfileId 5
    if ($null -eq $ep) {
        Add-Result $Id 'FAIL' 'no CDP endpoint for the running browser; cannot verify the break from inside it'
        return
    }
    $t = Invoke-BrowserTrace $ep 25
    # A CDP failure before the navigation ran proves nothing about the break.
    [void](Assert-That $Id ($t.Navigated -and -not $t.OK) ('in-browser trace after break navigated=' + $t.Navigated + ' ok=' + $t.OK + ' loc=' + $t.Loc + ' ' + $t.Error))
}

# ---------------------------------------------------------------- proxyctl helpers

function Get-ProfileView([string]$Id) {
    $r = Invoke-Api 'GET' '/api/profiles'
    if ($r.Status -ne 200) { return $null }
    return @($r.Json.profiles) | Where-Object { $_.id -eq $Id } | Select-Object -First 1
}

function Get-ProfileCreds([string]$Id) {
    $r = Invoke-Api 'POST' ('/api/profiles/' + $Id + '/proxy-url') @{}
    if ($r.Status -ne 200 -or -not $r.Json.http_proxy_url) { return $null }
    $u = [Uri]$r.Json.http_proxy_url
    $ui = $u.UserInfo
    $i = $ui.IndexOf(':')
    $user = [Uri]::UnescapeDataString($ui.Substring(0, $i))
    $pass = [Uri]::UnescapeDataString($ui.Substring($i + 1))
    Add-Secret $user -DisplayOnly
    Add-Secret $pass
    Add-Secret $r.Json.http_proxy_url
    Add-Secret $r.Json.proxy_url
    return [pscustomobject]@{ User = $user; Pass = $pass; Port = $u.Port }
}

function Get-ListenerTarget([string]$ProfileId) {
    $cfg = Join-Path $script:StateDir 'runtime\config.yaml'
    if (-not (Test-Path -LiteralPath $cfg)) { return '<no config.yaml>' }
    $lines = [IO.File]::ReadAllLines($cfg)
    $name = 'prof_' + $ProfileId
    for ($i = 0; $i -lt $lines.Length; $i++) {
        if ($lines[$i] -notmatch ('^\s*(-\s+)?name:\s*' + [regex]::Escape($name) + '\s*$')) { continue }
        $start = $i
        while ($start -gt 0 -and $lines[$start] -notmatch '^\s*-\s') { $start-- }
        $indent = ([regex]::Match($lines[$start], '^\s*')).Length
        for ($j = $start; $j -lt $lines.Length; $j++) {
            if ($j -gt $start) {
                $lead = ([regex]::Match($lines[$j], '^\s*')).Length
                if ($lines[$j].Trim() -ne '' -and ($lead -lt $indent -or ($lead -eq $indent -and $lines[$j] -match '^\s*-\s'))) { break }
            }
            $pm = [regex]::Match($lines[$j], '^\s*(-\s+)?proxy:\s*(\S+)\s*$')
            if ($pm.Success) { return $pm.Groups[2].Value.Trim('"', "'") }
        }
    }
    return '<listener not found>'
}

function Get-TopLevelYamlValue([string]$Yaml, [string]$Key) {
    # Missing key and explicit empty string both mean "disabled".
    $m = [regex]::Match($Yaml, '(?m)^' + [regex]::Escape($Key) + ':[ \t]*(.*?)[ \t]*\r?$')
    if (-not $m.Success) { return '' }
    return $m.Groups[1].Value.Trim('"', "'")
}

function New-ExitPolicy([string]$AnchorMode, [string]$AnchorCC, [int]$Interval) {
    $ep = [ordered]@{
        enabled              = $true
        anchor_mode          = $AnchorMode
        monitor_interval_sec = $Interval
        timeout_sec          = $ProbeTimeoutSec
    }
    if ($AnchorCC) { $ep.anchor = @{ country_code = $AnchorCC } }
    return $ep
}

function Import-Node([string]$Label, [string]$Uri) {
    if (Test-NodeIsMapping $Uri) {
        $r = Invoke-Api 'POST' '/api/import/yaml' @{ name = $Label; content = ("proxies:`n  - " + $Uri.Trim() + "`n") }
    } else {
        $r = Invoke-Api 'POST' '/api/import/uri' @{ name = $Label; uri = $Uri }
    }
    if ($r.Status -ne 200) { throw ('import ' + $Label + ' failed: HTTP ' + $r.Status + ' ' + $r.Error) }
    $nodes = @($r.Json.source.nodes)
    if ($nodes.Count -ne 1) { throw ('import ' + $Label + ' produced ' + $nodes.Count + ' nodes, expected 1') }
    $node = $nodes[0]
    Register-NodeConfigSecrets $node
    return $node.id
}

function New-Chain([string]$Name, [string]$NodeId) {
    $r = Invoke-Api 'POST' '/api/chains' @{ name = $Name; hop_ids = @($NodeId) }
    if ($r.Status -ne 200) { throw ('chain ' + $Name + ' failed: HTTP ' + $r.Status + ' ' + $r.Error) }
    return $r.Json.chain.id
}

function New-Profile([string]$Name, [string]$ChainId, $ExitPolicy) {
    $r = Invoke-Api 'POST' '/api/profiles' ([ordered]@{ name = $Name; chain_id = $ChainId; exit_policy = $ExitPolicy; apply = $true })
    if ($r.Status -ne 200) { throw ('profile ' + $Name + ' failed: HTTP ' + $r.Status + ' ' + $r.Error) }
    $id = [string]$r.Json.profile.id
    if ($id -notmatch '^prof_[0-9a-f]{12}$') { throw ('unexpected profile id format') }
    $script:ProfileIds.Add($id)
    return $id
}

function Update-Profile([string]$Id, [string]$Name, [string]$ChainId, $ExitPolicy) {
    $body = [ordered]@{ name = $Name; chain_id = $ChainId; apply = $true }
    if ($null -ne $ExitPolicy) { $body.exit_policy = $ExitPolicy }
    return Invoke-Api 'PUT' ('/api/profiles/' + $Id) $body
}

function Invoke-Preflight([string]$Id) {
    $r = Invoke-Api 'POST' ('/api/profiles/' + $Id + '/preflight') @{} (($ProbeTimeoutSec * 3) + 30)
    $gate = $null
    if ($r.Json -and $r.Json.gate) { $gate = $r.Json.gate; Add-SensitiveIP ([string]$gate.probe.egress_ip) }
    return [pscustomobject]@{ Status = $r.Status; Gate = $gate; Error = $r.Error }
}

function Format-Gate($Gate) {
    if ($null -eq $Gate) { return 'gate=<none>' }
    return ('allowed={0} country={1} egress={2} reason={3}' -f $Gate.allowed, $Gate.probe.country, $Gate.probe.egress_ip, $Gate.reason)
}

function Set-InjectedBreak([string]$ProfileId, [string]$Violation, [string]$CountryCode) {
    $dir = Join-Path $script:StateDir ('profiles\' + $ProfileId)
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
    $st = [ordered]@{
        active       = $true
        triggered_at = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
        violation    = $Violation
        reason       = 'injected by p8 acceptance kit'
    }
    if ($CountryCode) { $st.observed_exit = @{ country_code = $CountryCode } }
    [IO.File]::WriteAllText((Join-Path $dir 'circuit-break.json'), ($st | ConvertTo-Json -Compress), (New-Object Text.UTF8Encoding($false)))
    $r = Invoke-Api 'POST' '/api/apply' @{}
    return $r.Status
}

function Wait-CircuitBreak([string]$Id, [int]$WindowSec) {
    $deadline = (Get-Date).AddSeconds($WindowSec)
    $started = Get-Date
    $nextNote = 30
    while ((Get-Date) -lt $deadline) {
        $p = Get-ProfileView $Id
        if ($p -and $p.circuit_break -and $p.circuit_break.active) {
            return [pscustomobject]@{ Tripped = $true; Seconds = [int]((Get-Date) - $started).TotalSeconds; Break = $p.circuit_break }
        }
        $elapsed = [int]((Get-Date) - $started).TotalSeconds
        if ($elapsed -ge $nextNote) { Write-Log ('  ... waiting for supervisor: {0}s / {1}s' -f $elapsed, $WindowSec); $nextNote += 30 }
        Start-Sleep -Seconds 3
    }
    return [pscustomobject]@{ Tripped = $false; Seconds = $WindowSec; Break = $null }
}

function Invoke-NegativeAndAudit([string]$Scenario, [string]$ProfileId, [bool]$ExpectBroken) {
    if ($SkipNegativeProbes) {
        Add-Result ($Scenario + '.negative') 'SKIP' '-SkipNegativeProbes'
    } else {
        $n = Invoke-Api 'POST' ('/api/profiles/' + $ProfileId + '/negative-probes') @{} 60
        if ($n.Status -ne 200) {
            Add-Result ($Scenario + '.negative') 'FAIL' ('negative-probes HTTP ' + $n.Status + ' ' + $n.Error)
        } else {
            $summary = (@($n.Json.results) | ForEach-Object { $_.id + '=' + $_.status }) -join ', '
            $auth = @($n.Json.results) | Where-Object { $_.id -eq 'proxy_auth_fail_closed' } | Select-Object -First 1
            $nl = @($n.Json.results) | Where-Object { $_.id -eq 'non_loopback_exposure' } | Select-Object -First 1
            [void](Assert-That ($Scenario + '.negative.proxy_auth') ($auth -and $auth.status -eq 'blocked') ('proxy_auth_fail_closed=' + $auth.status))
            [void](Assert-That ($Scenario + '.negative.non_loopback') ($nl -and $nl.status -ne 'exposed') ('non_loopback_exposure=' + $nl.status))
            Add-Result ($Scenario + '.negative.host') 'INFO' ('host-level probes (firewall dependent): ' + $summary)
        }
    }
    $a = Invoke-Api 'POST' ('/api/profiles/' + $ProfileId + '/audit-report') @{} 60
    if ($a.Status -ne 200 -or -not $a.Json.markdown) {
        Add-Result ($Scenario + '.audit') 'FAIL' ('audit-report HTTP ' + $a.Status + ' ' + $a.Error)
        return
    }
    $md = [string]$a.Json.markdown
    $leaks = @()
    foreach ($s in $script:LeakChecks) { if ($md.Contains($s)) { $leaks += 'credential-or-node' } }
    foreach ($ip in $script:SensitiveIPs) { if ($md.Contains($ip)) { $leaks += 'full-ip' } }
    [void](Assert-That ($Scenario + '.audit.redacted') ($leaks.Count -eq 0) ('report bytes=' + $md.Length + ' leaks=' + (($leaks | Sort-Object -Unique) -join ',') + ' score=' + $a.Json.score))
    if ($md -match '/(24|48)/(24|48)') { Add-Result ($Scenario + '.audit.cosmetic') 'INFO' 'report re-masks already-masked prefixes (e.g. x.y.z.0/24/24); no leak, cosmetic' }
    $hasBreak = $md.Contains('circuit_break: **active**')
    [void](Assert-That ($Scenario + '.audit.break_state') ($hasBreak -eq $ExpectBroken) ('circuit_break active in report=' + $hasBreak + ' expected=' + $ExpectBroken))
    $file = Join-Path $OutDir ('audit-' + $Scenario + '.md')
    [IO.File]::WriteAllText($file, (Protect-Text $md), (New-Object Text.UTF8Encoding($false)))
}

function Test-ListenerLoopbackOnly([string]$Id, [int[]]$Ports, [int]$CorePid) {
    $tbl = Get-TcpListeners
    if ($null -eq $tbl.Rows) {
        $why = 'UNVERIFIED (fail-closed): no TCP listener table available, method=' + $tbl.Method
        Add-Result ($Id + '.loopback_only') 'FAIL' $why
        if ($CorePid -gt 0) { Add-Result ($Id + '.no_tcp_controller') 'FAIL' $why }
        return
    }
    $bad = @()
    $seen = @()
    foreach ($c in @($tbl.Rows | Where-Object { $Ports -contains [int]$_.Port })) {
        $seen += ('{0}:{1}' -f $c.Address, $c.Port)
        if ($c.Address -ne '127.0.0.1') { $bad += ('{0}:{1}' -f $c.Address, $c.Port) }
    }
    [void](Assert-That ($Id + '.loopback_only') ($seen.Count -gt 0 -and $bad.Count -eq 0) ('method=' + $tbl.Method + ' listening=' + ($seen -join ',') + ' non-loopback=' + ($bad -join ',')))
    if ($CorePid -gt 0) {
        $coreListen = @($tbl.Rows | Where-Object { [int]$_.Pid -eq $CorePid })
        $extra = @($coreListen | Where-Object { $Ports -notcontains [int]$_.Port -or $_.Address -ne '127.0.0.1' } | ForEach-Object { '{0}:{1}' -f $_.Address, $_.Port })
        [void](Assert-That ($Id + '.no_tcp_controller') ($coreListen.Count -gt 0 -and $extra.Count -eq 0) ('method=' + $tbl.Method + ' core listeners=' + (($coreListen | ForEach-Object { $_.Port }) -join ',') + ' unexpected=' + ($extra -join ',')))
    } else {
        Add-Result ($Id + '.no_tcp_controller') 'FAIL' 'UNVERIFIED (fail-closed): core pid unknown'
    }
}

# ---------------------------------------------------------------- sandbox / core

function Get-RealDataFingerprint {
    $out = @()
    foreach ($root in @((Join-Path $env:APPDATA 'proxyctl'), (Join-Path $env:LOCALAPPDATA 'proxyctl'))) {
        if (-not (Test-Path -LiteralPath $root)) { $out += ($root + '|absent'); continue }
        $items = @(Get-ChildItem -LiteralPath $root -Recurse -Depth 2 -Force -ErrorAction SilentlyContinue |
                Where-Object { -not $_.PSIsContainer } |
                ForEach-Object { $_.FullName + '|' + $_.Length + '|' + $_.LastWriteTimeUtc.Ticks })
        $out += ($root + '|' + (($items | Sort-Object) -join ';'))
    }
    $sha = [Security.Cryptography.SHA256]::Create()
    $h = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes(($out -join "`n")))
    return ([BitConverter]::ToString($h) -replace '-', '').ToLowerInvariant()
}

function Get-PipeNames {
    try { return @([IO.Directory]::GetFiles('\\.\pipe\') | ForEach-Object { [IO.Path]::GetFileName($_) }) } catch { return @() }
}

function Get-SandboxProcesses {
    $out = @()
    foreach ($p in [Diagnostics.Process]::GetProcesses()) {
        if ($p.Id -eq $PID -or $p.Id -le 4) { continue }
        $exe = $null
        $cmd = $null
        if ($script:NativeOk) {
            $exe = [P8Acc.Native]::ImagePath($p.Id)
            $cmd = [P8Acc.Native]::CommandLine($p.Id)
        } else {
            try { $exe = $p.Path } catch { }
        }
        if (($exe -and $exe.IndexOf($RunToken, [StringComparison]::OrdinalIgnoreCase) -ge 0) -or
            ($cmd -and $cmd.IndexOf($RunToken, [StringComparison]::OrdinalIgnoreCase) -ge 0)) {
            $out += [pscustomobject]@{ ProcessId = $p.Id; ExecutablePath = $exe }
        }
    }
    return $out
}

function Set-SandboxEnv([string]$Name, [string]$Value) {
    if (-not $script:SavedEnv.ContainsKey($Name)) {
        $script:SavedEnv[$Name] = [Environment]::GetEnvironmentVariable($Name, 'Process')
    }
    [Environment]::SetEnvironmentVariable($Name, $Value, 'Process')
}

function Restore-Env {
    foreach ($k in @($script:SavedEnv.Keys)) {
        [Environment]::SetEnvironmentVariable($k, $script:SavedEnv[$k], 'Process')
    }
}

function Get-VerifiedCore {
    $pin = Get-Content -LiteralPath (Join-Path $RepoRoot 'desktop\windows\mihomo.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    $winLock = Get-Content -LiteralPath (Join-Path $RepoRoot 'desktop\windows\core.lock') -Raw -Encoding UTF8 | ConvertFrom-Json
    $rootLock = Get-Content -LiteralPath (Join-Path $RepoRoot 'core.lock') -Raw -Encoding UTF8 | ConvertFrom-Json
    [void](Assert-That 'P.core.lock_versions' (($pin.version -eq $rootLock.version) -and ($winLock.version -eq $rootLock.version) -and ($winLock.platform -eq 'windows-amd64')) ('core.lock=' + $rootLock.version + ' windows lock=' + $winLock.version + '/' + $winLock.platform + ' archive pin=' + $pin.version))

    $dest = Join-Path $script:DataDir 'bin\mihomo.exe'
    New-Item -ItemType Directory -Path (Split-Path -Parent $dest) -Force | Out-Null
    if ($CorePath) {
        if (-not (Test-Path -LiteralPath $CorePath)) { throw 'CorePath does not exist' }
        Copy-Item -LiteralPath $CorePath -Destination $dest -Force
        Add-Result 'P.core.source' 'INFO' 'using operator-supplied core (copied into sandbox)'
    } else {
        $url = 'https://github.com/MetaCubeX/mihomo/releases/download/{0}/{1}' -f $pin.version, $pin.archive
        $zip = Join-Path $Sandbox 'dl\mihomo.zip'
        New-Item -ItemType Directory -Path (Split-Path -Parent $zip) -Force | Out-Null
        Write-Log ('downloading pinned core ' + $pin.archive)
        Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing
        $zipHash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
        if (-not (Assert-That 'P.core.archive_sha256' ($zipHash -eq $pin.sha256.ToLowerInvariant()) ('archive sha256=' + $zipHash))) { throw 'archive digest mismatch' }
        $ex = Join-Path $Sandbox 'dl\x'
        Expand-Archive -LiteralPath $zip -DestinationPath $ex -Force
        $exe = @(Get-ChildItem -LiteralPath $ex -File -Filter '*.exe')
        if ($exe.Count -ne 1 -or $exe[0].Name -ne $pin.executable) { throw 'unexpected archive content' }
        Copy-Item -LiteralPath $exe[0].FullName -Destination $dest -Force
    }
    $hash = (Get-FileHash -LiteralPath $dest -Algorithm SHA256).Hash.ToLowerInvariant()
    if (-not (Assert-That 'P.core.exe_sha256' ($hash -eq $winLock.sha256.ToLowerInvariant()) ('mihomo.exe sha256=' + $hash + ' lock=' + $winLock.sha256))) { throw 'core digest mismatch' }
    $v = Invoke-Native $dest @('-v') $Sandbox 30
    [void](Assert-That 'P.core.version' ($v.ExitCode -eq 0 -and $v.Output -like ('*' + $winLock.version + '*')) (($v.Output -split "`n")[0]))
    $lockCopy = Join-Path $Sandbox 'core.lock'
    Copy-Item -LiteralPath (Join-Path $RepoRoot 'desktop\windows\core.lock') -Destination $lockCopy -Force
    return [pscustomobject]@{ Path = $dest; Lock = $lockCopy }
}

function Get-ProxyctlBinary {
    $dest = Join-Path $Sandbox 'bin\proxyctl.exe'
    New-Item -ItemType Directory -Path (Split-Path -Parent $dest) -Force | Out-Null
    if ($ProxyctlExe) {
        Copy-Item -LiteralPath $ProxyctlExe -Destination $dest -Force
        Add-Result 'P.build' 'INFO' 'using operator-supplied proxyctl.exe (copied into sandbox)'
        return $dest
    }
    $go = (Get-Command go -ErrorAction SilentlyContinue | Select-Object -First 1).Source
    if (-not $go) {
        $cand = Join-Path $env:ProgramFiles 'Go\bin\go.exe'
        if (Test-Path -LiteralPath $cand) { $go = $cand }
    }
    if (-not $go) { throw 'Go toolchain not found; pass -ProxyctlExe' }
    $r = Invoke-Native $go @('build', '-o', $dest, './cmd/proxyctl') $RepoRoot 900
    if (-not (Assert-That 'P.build' ($r.ExitCode -eq 0 -and (Test-Path -LiteralPath $dest)) ('go build ./cmd/proxyctl exit=' + $r.ExitCode + ' ' + $r.Output))) { throw 'build failed' }
    return $dest
}

# ---------------------------------------------------------------- main

$realBefore = $null
$pipesBefore = @()
$exe = $null
$core = $null

function New-RandomLabel { return ('acc' + [guid]::NewGuid().ToString('N').Substring(0, 12)) }

if ($PromptNodes -and -not $SelfTest) {
    foreach ($pair in @(@('NodeA', 'node A (country X)'), @('NodeB', 'node B (country Y)'))) {
        $ss = Read-Host -AsSecureString ('Paste URI for ' + $pair[1])
        $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($ss)
        try { Set-Variable -Name $pair[0] -Value ([Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)) }
        finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr) }
    }
}
if ($SelfTest) {
    # Documentation-only addresses (RFC 5737): never routable, so every exit probe is unknown.
    $NodeA = 'socks5://' + (New-RandomLabel) + ':' + (New-RandomLabel) + '@203.0.113.10:1080#' + (New-RandomLabel)
    $NodeB = 'socks5://' + (New-RandomLabel) + ':' + (New-RandomLabel) + '@198.51.100.20:1080#' + (New-RandomLabel)
    $NodeCN = ''
    $NodeUnsupported = ''
    if (-not $CountryA) { $CountryA = 'US' }
    if (-not $CountryB) { $CountryB = 'JP' }
}
$DeadNode = 'socks5://' + (New-RandomLabel) + ':' + (New-RandomLabel) + '@192.0.2.1:1080#' + (New-RandomLabel)
foreach ($u in @($NodeA, $NodeB, $NodeCN, $NodeUnsupported, $DeadNode)) { Register-NodeUriSecrets $u }
if (-not $SelfTest -and ([string]::IsNullOrWhiteSpace($NodeA) -or [string]::IsNullOrWhiteSpace($NodeB))) {
    Write-Host 'Node A and node B are required (-NodeA/-NodeB, PROXYCTL_ACCEPT_NODE_A/B, or -PromptNodes). Use -SelfTest for a plumbing run without nodes.'
    exit 2
}
foreach ($cc in @($CountryA, $CountryB)) {
    if ($cc -and $cc -notmatch '^[A-Za-z]{2}$') { Write-Host 'CountryA/CountryB must be ISO-3166 alpha-2 codes'; exit 2 }
}
if ($CountryA) { $CountryA = $CountryA.ToUpperInvariant() }
if ($CountryB) { $CountryB = $CountryB.ToUpperInvariant() }

try {
    New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
    $script:LogFile = Join-Path $OutDir 'acceptance.log'
    $mode = 'REAL NODES'
    if ($SelfTest) { $mode = 'SELFTEST (no real nodes)' }

    Write-Section ('P8 real-node acceptance kit - ' + $mode)
    Write-Log ('run token : ' + $RunToken)
    Write-Log ('report dir: ' + $OutDir)
    Write-Log ('interval  : monitor_interval_sec=' + $MonitorIntervalSec + ' timeout_sec=' + $ProbeTimeoutSec)

    # -------- P: sandbox, isolation and core
    Write-Section 'P  sandbox, isolation, core verification'
    $realBefore = Get-RealDataFingerprint
    $pipesBefore = Get-PipeNames
    New-Item -ItemType Directory -Path $Sandbox -Force | Out-Null
    $script:HomeDir = Join-Path $Sandbox 'home'
    $script:StateDir = Join-Path $Sandbox 'state'
    $script:DataDir = Join-Path $Sandbox 'data'
    foreach ($d in @($script:HomeDir, $script:StateDir, $script:DataDir)) { New-Item -ItemType Directory -Path $d -Force | Out-Null }
    $realRoots = @((Join-Path $env:APPDATA 'proxyctl'), (Join-Path $env:LOCALAPPDATA 'proxyctl'))
    $isolated = $true
    foreach ($d in @($script:HomeDir, $script:StateDir, $script:DataDir)) {
        foreach ($r in $realRoots) { if ($d.StartsWith($r, [StringComparison]::OrdinalIgnoreCase)) { $isolated = $false } }
        if ($d.IndexOf($RunToken, [StringComparison]::OrdinalIgnoreCase) -lt 0) { $isolated = $false }
    }
    [void](Assert-That 'P.sandbox.isolated' ($isolated -and $PipeName -ne 'proxyctl-mihomo' -and -not ($pipesBefore -contains $PipeName)) ('sandbox=%TEMP%\' + $RunToken + ' pipe=' + $PipePath))

    $exe = Get-ProxyctlBinary
    $core = Get-VerifiedCore

    $script:ServeToken = ([guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N'))
    Add-Secret $script:ServeToken
    Set-SandboxEnv 'PROXYCTL_HOME' $script:HomeDir
    Set-SandboxEnv 'PROXYCTL_STATE' $script:StateDir
    Set-SandboxEnv 'PROXYCTL_DATA' $script:DataDir
    Set-SandboxEnv 'PROXYCTL_CONTROLLER_PIPE' $PipePath
    Set-SandboxEnv 'PROXYCTL_CORE' $core.Path
    Set-SandboxEnv 'PROXYCTL_CORE_LOCK' $core.Lock
    Set-SandboxEnv 'PROXYCTL_SERVE_TOKEN' $script:ServeToken
    if ($NoBrowserCdp) { Set-SandboxEnv 'PROXYCTL_ACCEPTANCE_BROWSER_CDP' $null }
    else { Set-SandboxEnv 'PROXYCTL_ACCEPTANCE_BROWSER_CDP' '1' }
    Set-SandboxEnv 'HTTP_PROXY' $null
    Set-SandboxEnv 'HTTPS_PROXY' $null
    Set-SandboxEnv 'ALL_PROXY' $null

    $cv = Invoke-Native $exe @('core', 'verify') $Sandbox 60
    [void](Assert-That 'P.core.proxyctl_verify' ($cv.ExitCode -eq 0) ('proxyctl core verify exit=' + $cv.ExitCode))
    $tampered = Join-Path $Sandbox 'tampered\mihomo.exe'
    New-Item -ItemType Directory -Path (Split-Path -Parent $tampered) -Force | Out-Null
    Copy-Item -LiteralPath $core.Path -Destination $tampered -Force
    $fs = [IO.File]::Open($tampered, 'Append')
    $fs.WriteByte(0)
    $fs.Close()
    $tv = Invoke-Native $exe @('core', 'verify', '--core', $tampered) $Sandbox 60
    [void](Assert-That 'P.core.tampered_rejected' ($tv.ExitCode -ne 0) ('tampered core verify exit=' + $tv.ExitCode))

    $servePort = Get-FreePort
    $script:ApiBase = 'http://127.0.0.1:' + $servePort
    $script:ServeProc = Start-Process -FilePath $exe -ArgumentList @('serve', '--port', "$servePort", '--api-only') `
        -WorkingDirectory $Sandbox -NoNewWindow -PassThru `
        -RedirectStandardOutput (Join-Path $Sandbox 'serve.out.log') -RedirectStandardError (Join-Path $Sandbox 'serve.err.log')
    $healthy = $false
    for ($i = 0; $i -lt 60; $i++) {
        Start-Sleep -Milliseconds 500
        if ($script:ServeProc.HasExited) { break }
        $h = Invoke-Api 'GET' '/api/health' $null 5
        if ($h.Status -eq 200) { $healthy = $true; break }
    }
    if (-not (Assert-That 'P.serve.up' $healthy ('serve on 127.0.0.1:' + $servePort + ' (api-only, bearer token)'))) {
        $errLog = Join-Path $Sandbox 'serve.err.log'
        if (Test-Path -LiteralPath $errLog) { Write-Log ('serve stderr: ' + (Get-Content -LiteralPath $errLog -Raw -Encoding UTF8)) }
        throw 'serve did not become healthy'
    }
    $unauth = [Net.HttpWebRequest]::Create($script:ApiBase + '/api/status')
    $unauth.Proxy = $null
    $unauthStatus = 0
    try { $unauthStatus = [int]$unauth.GetResponse().StatusCode } catch { $we = Get-InnerWebException $_.Exception; if ($we -and $we.Response) { $unauthStatus = [int]$we.Response.StatusCode } }
    [void](Assert-That 'P.serve.auth_required' ($unauthStatus -eq 401) ('GET /api/status without token -> ' + $unauthStatus))

    $init = Invoke-Api 'POST' '/api/init' @{ auto_port = $true }
    if (-not (Assert-That 'P.init' ($init.Status -eq 200) ('init HTTP ' + $init.Status + ' global port=' + $init.Json.port))) { throw 'init failed' }
    $globalPort = [int]$init.Json.port

    $nodeAId = Import-Node 'acc-node-a' $NodeA
    $nodeBId = Import-Node 'acc-node-b' $NodeB
    $deadId = Import-Node 'acc-node-dead' $DeadNode
    $chainA = New-Chain 'acc-chain-a' $nodeAId
    $chainB = New-Chain 'acc-chain-b' $nodeBId
    $chainDead = New-Chain 'acc-chain-dead' $deadId
    Add-Result 'P.import' 'PASS' 'imported node A, node B, unreachable TEST-NET node; chains a/b/dead created'

    $anchored = New-Profile 'acc-anchored' $chainA (New-ExitPolicy 'country' '' $MonitorIntervalSec)
    $probeB = New-Profile 'acc-probe-b' $chainB (New-ExitPolicy 'any' '' -1)

    $start = Invoke-Api 'POST' '/api/start' @{} 90
    $script:CoreStarted = ($start.Status -eq 200)
    if (-not (Assert-That 'P.core.start' $script:CoreStarted ('POST /api/start HTTP ' + $start.Status + ' ' + $start.Error))) { throw 'core start failed' }
    $corePid = 0
    $pidFile = Join-Path $script:StateDir 'runtime\core.pid'
    if (Test-Path -LiteralPath $pidFile) {
        $pidRaw = (Get-Content -LiteralPath $pidFile -Raw).Trim()
        try { $corePid = [int](($pidRaw | ConvertFrom-Json).pid) } catch { [void][int]::TryParse($pidRaw, [ref]$corePid) }
    }
    if ($corePid -le 0) {
        $coreProc = @(Get-SandboxProcesses | Where-Object { $_.ExecutablePath -and $_.ExecutablePath -like '*\mihomo.exe' })
        if ($coreProc.Count -eq 1) { $corePid = [int]$coreProc[0].ProcessId }
    }

    $cfgText = [IO.File]::ReadAllText((Join-Path $script:StateDir 'runtime\config.yaml'))
    $pipeOk = $cfgText.Contains('external-controller-pipe: ' + $PipePath) -or $cfgText.Contains("external-controller-pipe: '" + $PipePath + "'")
    $noTcpCtl = (Get-TopLevelYamlValue $cfgText 'external-controller') -eq ''
    $noUi = (Get-TopLevelYamlValue $cfgText 'external-ui') -eq ''
    $noLan = -not ($cfgText -match '(?m)^allow-lan:\s*true')
    [void](Assert-That 'P.redline.config' ($pipeOk -and $noTcpCtl -and $noUi -and $noLan) ('pipe controller=' + $pipeOk + ' no external-controller=' + $noTcpCtl + ' no external-ui=' + $noUi + ' allow-lan off=' + $noLan))
    $pipeLive = (Get-PipeNames) -contains $PipeName
    [void](Assert-That 'P.redline.pipe_live' $pipeLive ('sandbox pipe present=' + $pipeLive))

    $anchoredView = Get-ProfileView $anchored
    $probeBView = Get-ProfileView $probeB
    Test-ListenerLoopbackOnly 'P.redline' @($globalPort, [int]$anchoredView.port, [int]$probeBView.port) $corePid

    $credsA = Get-ProfileCreds $anchored
    $credsB = Get-ProfileCreds $probeB
    $noAuth = Invoke-RawConnect ('127.0.0.1:' + $credsA.Port) ''
    $badAuth = Invoke-RawConnect ('127.0.0.1:' + $credsA.Port) ('Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes('nobody:wrong')))
    [void](Assert-That 'P.redline.auth_required' ($noAuth -match ' 407' -and $badAuth -match ' (407|403)') ('no-auth -> ' + $noAuth + ' ; bad-auth -> ' + $badAuth))

    # -------- S1
    Write-Section 'S1 launch with country anchor on node A'
    $ccA = $CountryA
    $ccB = $CountryB
    $listenerLocA = ''
    $pfB = Invoke-Preflight $probeB
    $pfA = Invoke-Preflight $anchored
    Add-Result 'S1.preflight_b' 'INFO' ('node B ' + (Format-Gate $pfB.Gate))
    if ($SelfTest) {
        [void](Assert-That 'S1.gate_fail_closed' ($pfA.Status -eq 200 -and $pfA.Gate -and -not $pfA.Gate.allowed) ('unreachable upstream must be refused: ' + (Format-Gate $pfA.Gate)))
    } else {
        $okA = $pfA.Status -eq 200 -and $pfA.Gate -and $pfA.Gate.allowed
        [void](Assert-That 'S1.gate_a_allowed' $okA ('node A ' + (Format-Gate $pfA.Gate)))
        $obsA = if ($pfA.Gate) { [string]$pfA.Gate.probe.country } else { '' }
        $obsB = if ($pfB.Gate) { [string]$pfB.Gate.probe.country } else { '' }
        if ($ccA) { [void](Assert-That 'S1.country_a_expected' ($obsA -eq $ccA) ('observed=' + $obsA + ' expected=' + $ccA)) } else { $ccA = $obsA }
        if ($ccB) { [void](Assert-That 'S1.country_b_expected' ($obsB -eq $ccB) ('observed=' + $obsB + ' expected=' + $ccB)) } else { $ccB = $obsB }
        if (-not (Assert-That 'S1.countries_differ' ($ccA -and $ccB -and $ccA -ne $ccB) ('A=' + $ccA + ' B=' + $ccB))) { throw 'precondition: node A and node B must exit in different countries' }
        $trace = Invoke-ProxiedTrace $credsA.Port $credsA.User $credsA.Pass
        [void](Assert-That 'S1.listener_traffic' $trace.OK ('independent trace via listener: ok=' + $trace.OK + ' loc=' + $trace.Loc + ' ip=' + $trace.Ip + ' ' + $trace.Error))
        if ($trace.OK -and $trace.Loc -ne $ccA) { Add-Result 'S1.geo_sources_differ' 'INFO' ('cloudflare loc=' + $trace.Loc + ' vs gate country=' + $ccA + ' (different geo databases)') }
        $listenerLocA = $trace.Loc
    }
    $put = Update-Profile $anchored 'acc-anchored' $chainA (New-ExitPolicy 'country' $ccA $MonitorIntervalSec)
    $v = Get-ProfileView $anchored
    [void](Assert-That 'S1.anchor_bound' ($put.Status -eq 200 -and $v.exit_policy.anchor_mode -eq 'country' -and $v.exit_policy.anchor.country_code -eq $ccA) ('anchor_mode=' + $v.exit_policy.anchor_mode + ' anchor.country=' + $v.exit_policy.anchor.country_code))

    $browserUp = $false
    if ($SkipBrowserLaunch) {
        Add-Result 'S1.launch' 'SKIP' '-SkipBrowserLaunch'
    } else {
        Clear-DevToolsPortFile $anchored
        $l = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/launch') @{} (($ProbeTimeoutSec * 3) + 30)
        if ($SelfTest) {
            [void](Assert-That 'S1.launch_refused_unknown' ($l.Status -eq 403) ('launch HTTP ' + $l.Status + ' ' + $l.Error))
        } else {
            $browserUp = ($l.Status -eq 200 -and $l.Json.runtime.running)
            [void](Assert-That 'S1.launch' $browserUp ('launch HTTP ' + $l.Status + ' gate.allowed=' + $l.Json.gate.allowed + ' ' + $l.Error))
            if ($browserUp) { Test-BrowserExit 'S1' $anchored $ccA $listenerLocA }
        }
    }
    Invoke-NegativeAndAudit 'S1' $anchored $false

    # -------- S2
    Write-Section 'S2 switch anchored profile to node B -> drift -> circuit break'
    $put = Update-Profile $anchored 'acc-anchored' $chainB $null
    [void](Assert-That 'S2.chain_switched' ($put.Status -eq 200 -and $put.Json.profile.chain_id -eq $chainB) ('PUT chain -> B HTTP ' + $put.Status + ' reloaded=' + $put.Json.reloaded))
    if (-not $SelfTest) {
        $trace = Invoke-ProxiedTrace $credsA.Port $credsA.User $credsA.Pass
        Add-Result 'S2.listener_now_b' 'INFO' ('trace via anchored listener: ok=' + $trace.OK + ' loc=' + $trace.Loc + ' ip=' + $trace.Ip)
    }
    $injected = $false
    $tripped = $false
    if ($SelfTest) {
        Add-Result 'S2.supervisor_drift' 'SKIP' 'selftest has no real exits; drift cannot occur (see S5 for the live supervisor check)'
    } else {
        $window = [int][Math]::Ceiling($MonitorIntervalSec * 1.1) + $ProbeTimeoutSec + 20
        Write-Log ('waiting up to ' + $window + 's for supervisor drift detection')
        $w = Wait-CircuitBreak $anchored $window
        $tripped = $w.Tripped
        if ($tripped) {
            [void](Assert-That 'S2.supervisor_drift' ($w.Break.violation -eq 'country_drift') ('tripped after ' + $w.Seconds + 's violation=' + $w.Break.violation + ' observed=' + $w.Break.observed_exit.country_code))
        } else {
            Add-Result 'S2.supervisor_drift' 'FAIL' ('no circuit break within ' + $window + 's; periodic Supervisor did not trip (is Supervisor.Start wired into serve/desktop?)')
        }
    }
    if (-not $tripped) {
        if ($NoInjectFallback -and -not $SelfTest) {
            Add-Result 'S2.post_break' 'SKIP' 'no break and -NoInjectFallback; skipping S2 enforcement and S3'
        } else {
            $st = Set-InjectedBreak $anchored 'country_drift' $ccB
            $injected = $true
            Add-Result 'S2.injected_break' 'INFO' ('wrote sandbox circuit-break.json (country_drift) + POST /api/apply HTTP ' + $st + '; following checks validate enforcement only')
        }
    }
    if ($tripped -or $injected) {
        $v = Get-ProfileView $anchored
        [void](Assert-That 'S2.api_break_active' ($v.circuit_break -and $v.circuit_break.active) ('circuit_break.active=' + $v.circuit_break.active + ' violation=' + $v.circuit_break.violation))
        $target = Get-ListenerTarget $anchored
        [void](Assert-That 'S2.listener_reject' ($target -eq 'REJECT') ('compiled listener proxy=' + $target))
        $trace = Invoke-ProxiedTrace $credsA.Port $credsA.User $credsA.Pass
        if ($SelfTest) { Add-Result 'S2.listener_traffic_blocked' 'INFO' ('trace ok=' + $trace.OK + ' (selftest upstream is unreachable anyway)') }
        else { [void](Assert-That 'S2.listener_traffic_blocked' (-not $trace.OK) ('trace via anchored listener ok=' + $trace.OK + ' ' + $trace.Error)) }
        $pf = Invoke-Preflight $anchored
        [void](Assert-That 'S2.preflight_refused' ($pf.Status -eq 403) ('preflight HTTP ' + $pf.Status + ' ' + $pf.Error))
        if ($browserUp) {
            $rt = (Get-ProfileView $anchored).runtime
            $bridgeResp = if ($rt.bridge_addr) { Invoke-RawConnect ([string]$rt.bridge_addr) '' } else { 'no bridge' }
            Add-Result 'S2.bridge_probe' 'INFO' ('external CONNECT to bridge -> ' + $bridgeResp + ' (bridge only serves the browser process tree; outside callers are dropped)')
            if ($injected) {
                Add-Result 'S2.bridge_lock' 'SKIP' 'injected break does not call Bridge.Lock; only a supervisor trip locks the bridge'
                if (-not $NoBrowserCdp) { Test-BrowserBlocked 'S2.browser_blocked' $anchored }
            } elseif ($NoBrowserCdp) {
                Confirm-Manual 'S2.bridge_lock' 'Reload any HTTPS page in the launched browser: does it now fail to load (bridge 503 / tunnel failed)?'
            } else {
                Test-BrowserBlocked 'S2.bridge_lock' $anchored
            }
            $stop = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/stop') @{}
            $browserUp = $false
            Add-Result 'S2.browser_stopped' 'INFO' ('stop HTTP ' + $stop.Status)
        }
        $l = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/launch') @{} 60
        [void](Assert-That 'S2.launch_refused' ($l.Status -eq 403 -and -not $l.Json.gate) ('launch HTTP ' + $l.Status + ' (refused before any exit probe)'))
        $putKeep = Update-Profile $anchored 'acc-anchored' $chainB $null
        $v = Get-ProfileView $anchored
        [void](Assert-That 'S2.put_keeps_break' ($putKeep.Status -eq 200 -and $v.circuit_break -and $v.circuit_break.active) ('PUT without confirm keeps break=' + $v.circuit_break.active))
        Invoke-NegativeAndAudit 'S2' $anchored $true

        # -------- S3
        Write-Section 'S3 confirm-anchor clears the break and unlocks'
        $c = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/confirm-anchor') @{ anchor = @{ country_code = $ccB } }
        $v = Get-ProfileView $anchored
        [void](Assert-That 'S3.confirm_anchor' ($c.Status -eq 200 -and -not ($v.circuit_break -and $v.circuit_break.active)) ('confirm-anchor HTTP ' + $c.Status + ' reloaded=' + $c.Json.reloaded + ' break cleared=' + (-not ($v.circuit_break -and $v.circuit_break.active))))
        [void](Assert-That 'S3.anchor_updated' ($v.exit_policy.anchor.country_code -eq $ccB) ('anchor.country=' + $v.exit_policy.anchor.country_code))
        $target = Get-ListenerTarget $anchored
        [void](Assert-That 'S3.listener_restored' ($target -eq ('PROF_' + $anchored)) ('compiled listener proxy=' + $target))
        $pf = Invoke-Preflight $anchored
        if ($SelfTest) {
            [void](Assert-That 'S3.preflight_reachable' ($pf.Status -eq 200) ('preflight HTTP ' + $pf.Status + ' ' + (Format-Gate $pf.Gate) + ' (gate result itself is unknown in selftest)'))
        } else {
            [void](Assert-That 'S3.preflight_allowed' ($pf.Status -eq 200 -and $pf.Gate.allowed -and $pf.Gate.probe.country -eq $ccB) ('preflight ' + (Format-Gate $pf.Gate)))
            $trace = Invoke-ProxiedTrace $credsA.Port $credsA.User $credsA.Pass
            [void](Assert-That 'S3.listener_traffic' $trace.OK ('trace ok=' + $trace.OK + ' loc=' + $trace.Loc + ' ip=' + $trace.Ip))
            if (-not $SkipBrowserLaunch) {
                Clear-DevToolsPortFile $anchored
                $l = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/launch') @{} (($ProbeTimeoutSec * 3) + 30)
                $browserUp = ($l.Status -eq 200)
                [void](Assert-That 'S3.relaunch' $browserUp ('launch HTTP ' + $l.Status + ' ' + $l.Error))
                if ($browserUp) { Test-BrowserExit 'S3' $anchored $ccB $trace.Loc }
            }
        }
        Invoke-NegativeAndAudit 'S3' $anchored $false
    }

    # -------- S4
    Write-Section 'S4 CN veto / unsupported region (optional nodes)'
    if ($NodeCN) {
        $cnId = Import-Node 'acc-node-cn' $NodeCN
        $chainCN = New-Chain 'acc-chain-cn' $cnId
        $profCN = New-Profile 'acc-cn' $chainCN (New-ExitPolicy 'any' '' -1)
        $pf = Invoke-Preflight $profCN
        if ($pf.Gate -and $pf.Gate.allowed -and $pf.Gate.probe.country -ne 'CN') {
            Add-Result 'S4.cn_veto' 'SKIP' ('node is not a mainland exit: ' + (Format-Gate $pf.Gate))
        } else {
            [void](Assert-That 'S4.cn_veto' ($pf.Gate -and -not $pf.Gate.allowed -and ([string]$pf.Gate.reason) -match 'mainland_cn') ('preflight ' + (Format-Gate $pf.Gate)))
            $l = Invoke-Api 'POST' ('/api/profiles/' + $profCN + '/launch') @{} (($ProbeTimeoutSec * 3) + 30)
            [void](Assert-That 'S4.cn_launch_refused' ($l.Status -eq 403) ('launch HTTP ' + $l.Status))
        }
        Invoke-NegativeAndAudit 'S4cn' $profCN $false
    } else {
        Add-Result 'S4.cn_veto' 'SKIP' 'no -NodeCN / PROXYCTL_ACCEPT_NODE_CN supplied'
    }
    if ($NodeUnsupported) {
        $unId = Import-Node 'acc-node-unsupported' $NodeUnsupported
        $chainUn = New-Chain 'acc-chain-unsupported' $unId
        $ep = New-ExitPolicy 'any' '' -1
        $ep.require_supported_area = $true
        $profUn = New-Profile 'acc-unsupported' $chainUn $ep
        $pf = Invoke-Preflight $profUn
        [void](Assert-That 'S4.unsupported_region' ($pf.Gate -and -not $pf.Gate.allowed) ('require_supported_area=true preflight ' + (Format-Gate $pf.Gate)))
        Invoke-NegativeAndAudit 'S4unsupported' $profUn $false
    } else {
        Add-Result 'S4.unsupported_region' 'SKIP' 'no -NodeUnsupported / PROXYCTL_ACCEPT_NODE_UNSUPPORTED supplied'
    }

    # -------- S5
    Write-Section 'S5 unreachable probe through the chain -> 3 unknowns -> break'
    # The browser from S3 stays up: the supervisor only watches profiles with a running isolated browser.
    $null = Invoke-Api 'POST' ('/api/profiles/' + $anchored + '/confirm-anchor') @{}
    $put = Update-Profile $anchored 'acc-anchored' $chainDead $null
    [void](Assert-That 'S5.chain_dead' ($put.Status -eq 200) ('PUT chain -> unreachable TEST-NET hop HTTP ' + $put.Status))
    $trace = Invoke-ProxiedTrace $credsA.Port $credsA.User $credsA.Pass 15
    [void](Assert-That 'S5.no_direct_fallback' (-not $trace.OK) ('trace via dead chain ok=' + $trace.OK + ' (must fail; success would mean DIRECT fallback)'))
    $pf = Invoke-Preflight $anchored
    [void](Assert-That 'S5.single_unknown_refuses' ($pf.Status -eq 200 -and $pf.Gate -and -not $pf.Gate.allowed) ('preflight ' + (Format-Gate $pf.Gate)))
    if ($SkipSupervisorWait) {
        Add-Result 'S5.unknown_streak_break' 'SKIP' '-SkipSupervisorWait'
    } elseif ($SelfTest) {
        Add-Result 'S5.unknown_streak_break' 'SKIP' 'selftest: the supervisor only watches profiles with a running isolated browser, and selftest has no real exit so launches are refused fail-closed; verified in the real-node run'
    } elseif (-not $browserUp) {
        Add-Result 'S5.unknown_streak_break' 'SKIP' 'no isolated browser running (S3 relaunch skipped or failed); the supervisor only watches running browsers'
    } else {
        $window = (3 * [int][Math]::Ceiling($MonitorIntervalSec * 1.1)) + (3 * $ProbeTimeoutSec) + 30
        Write-Log ('waiting up to ' + $window + 's for 3 consecutive unknown probes')
        $w = Wait-CircuitBreak $anchored $window
        if ($w.Tripped) {
            [void](Assert-That 'S5.unknown_streak_break' ($w.Break.violation -eq 'probe_unknown') ('tripped after ' + $w.Seconds + 's violation=' + $w.Break.violation))
            $target = Get-ListenerTarget $anchored
            [void](Assert-That 'S5.listener_reject' ($target -eq 'REJECT') ('compiled listener proxy=' + $target))
        } else {
            Add-Result 'S5.unknown_streak_break' 'FAIL' ('no circuit break within ' + $window + 's after 3 expected unknown ticks; periodic Supervisor did not run')
        }
    }
    $v = Get-ProfileView $anchored
    Invoke-NegativeAndAudit 'S5' $anchored ([bool]($v.circuit_break -and $v.circuit_break.active))
} catch {
    Add-Result 'RUN.aborted' 'FAIL' ('aborted: ' + $_.Exception.Message)
} finally {
    Write-Section 'C  cleanup'
    if ($script:ApiBase -and $script:ServeProc -and -not $script:ServeProc.HasExited) {
        foreach ($id in $script:ProfileIds) { try { [void](Invoke-Api 'POST' ('/api/profiles/' + $id + '/stop') @{} 20) } catch { } }
        try { [void](Invoke-Api 'POST' '/api/stop' @{} 30) } catch { }
    }
    if ($script:ServeProc -and -not $script:ServeProc.HasExited) {
        try { Stop-Process -Id $script:ServeProc.Id -Force -ErrorAction SilentlyContinue } catch { }
    }
    for ($i = 0; $i -lt 10; $i++) {
        $left = Get-SandboxProcesses
        if ($left.Count -eq 0) { break }
        foreach ($p in $left) { try { Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue } catch { } }
        Start-Sleep -Milliseconds 700
    }
    Restore-Env
    $left = Get-SandboxProcesses
    if ($script:LogFile) {
        $procMethod = if ($script:NativeOk) { 'image path + command line (ntdll)' } else { 'image path only' }
        [void](Assert-That 'C.no_processes' ($left.Count -eq 0) ('sandbox processes left=' + $left.Count + ' method=' + $procMethod))
        if (-not $script:NativeOk) {
            Add-Result 'C.no_processes_cmdline' 'MANUAL' ('command lines unavailable (' + $script:NativeError + '); check Task Manager for browsers whose command line contains proxyctl-p8acc-')
        }
        $pipeGone = -not ((Get-PipeNames) -contains $PipeName)
        for ($i = 0; $i -lt 10 -and -not $pipeGone; $i++) { Start-Sleep -Milliseconds 500; $pipeGone = -not ((Get-PipeNames) -contains $PipeName) }
        [void](Assert-That 'C.pipe_gone' $pipeGone ('sandbox pipe removed=' + $pipeGone))
    }
    $removed = $true
    if ((Test-Path -LiteralPath $Sandbox) -and $Sandbox.IndexOf('proxyctl-p8acc-', [StringComparison]::OrdinalIgnoreCase) -ge 0) {
        for ($i = 0; $i -lt 10; $i++) {
            try { Remove-Item -LiteralPath $Sandbox -Recurse -Force -ErrorAction Stop } catch { Start-Sleep -Milliseconds 800 }
            if (-not (Test-Path -LiteralPath $Sandbox)) { break }
        }
        $removed = -not (Test-Path -LiteralPath $Sandbox)
    }
    if ($script:LogFile) {
        [void](Assert-That 'C.sandbox_removed' $removed ('sandbox deleted=' + $removed))
        if ($realBefore) {
            $realAfter = Get-RealDataFingerprint
            [void](Assert-That 'C.real_data_untouched' ($realAfter -eq $realBefore) ('%APPDATA%\proxyctl and %LOCALAPPDATA%\proxyctl fingerprint unchanged=' + ($realAfter -eq $realBefore)))
        }
        Write-Section 'Summary'
        foreach ($s in 'PASS', 'FAIL', 'MANUAL', 'SKIP', 'INFO') {
            $n = @($script:Results | Where-Object { $_.Status -eq $s }).Count
            Write-Log ('{0,-6} {1}' -f $s, $n)
        }
        $fails = @($script:Results | Where-Object { $_.Status -eq 'FAIL' })
        foreach ($f in $fails) { Write-Log ('FAIL  ' + $f.Id) }
        $script:Results | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath (Join-Path $OutDir 'results.json') -Encoding UTF8
        Write-Log ('redacted report: ' + $OutDir + ' (do not commit)')
    }
}
exit $script:ExitCode
