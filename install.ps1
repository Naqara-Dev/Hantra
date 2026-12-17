# Hantra installer for Windows.
#
#   irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1 | iex
#
# Options, when run as a script block:
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1))) -Server
#
#   -Server         install the headless CLI (hantra serve, hantra mcp) instead of the desktop app
#   -Version TAG    install a specific release, for example v0.2.0 (default: latest)
#
# Environment: HANTRA_VERSION, HANTRA_SERVER=1 and HANTRA_DOWNLOAD_BASE (https
# mirror of the release files) work too, which helps with `irm | iex`.
# Every download is checked against the release's SHA256SUMS. Nothing is sent
# anywhere except the GitHub downloads themselves.

param(
    [switch]$Server,
    [string]$Version = $env:HANTRA_VERSION
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Repo = 'Naqara-Dev/Hantra'
if ($env:HANTRA_SERVER -eq '1') { $Server = [switch]$true }

function Fail($msg) {
    Write-Host "hantra: $msg" -ForegroundColor Red
    throw $msg
}

function Install-Hantra {
    if (-not [Environment]::Is64BitOperatingSystem) {
        Fail 'Hantra needs 64-bit Windows 10 or later.'
    }

    if (-not $Version -or $Version -eq 'latest') {
        $base = "https://github.com/$Repo/releases/latest/download"
    } else {
        if ($Version -notmatch '^v?[0-9A-Za-z.+-]+$') { Fail "invalid version: $Version" }
        if (-not $Version.StartsWith('v')) { $Version = "v$Version" }
        $base = "https://github.com/$Repo/releases/download/$Version"
    }
    if ($env:HANTRA_DOWNLOAD_BASE) {
        if (-not $env:HANTRA_DOWNLOAD_BASE.StartsWith('https://')) { Fail 'HANTRA_DOWNLOAD_BASE must start with https://' }
        $base = $env:HANTRA_DOWNLOAD_BASE.TrimEnd('/')
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("hantra-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        $sums = Join-Path $tmp 'SHA256SUMS'
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile $sums
        } catch {
            Fail "no release found at $base. See https://github.com/$Repo/releases, or try again in a few minutes if one was just published."
        }

        function Get-Asset($name) {
            Write-Host "Downloading $name"
            $dest = Join-Path $tmp $name
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $dest
            $line = Get-Content $sums | Where-Object { ($_ -split '\s+\*?')[1] -eq $name } | Select-Object -First 1
            if (-not $line) { Fail "$name is not listed in SHA256SUMS" }
            $want = ($line -split '\s+')[0].ToLowerInvariant()
            $got = (Get-FileHash -Algorithm SHA256 -Path $dest).Hash.ToLowerInvariant()
            if ($want -ne $got) { Fail "checksum mismatch for $name (expected $want, got $got)" }
            return $dest
        }

        if ($Server) {
            $zip = Get-Asset 'hantra-server-windows-amd64.zip'
            $binDir = Join-Path $env:LOCALAPPDATA 'Hantra\bin'
            New-Item -ItemType Directory -Force -Path $binDir | Out-Null
            Expand-Archive -Path $zip -DestinationPath $binDir -Force
            $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
            if (-not $userPath) { $userPath = '' }
            if (($userPath -split ';') -notcontains $binDir) {
                [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$binDir").TrimStart(';'), 'User')
                Write-Host "Added $binDir to your PATH. Open a new terminal to use it."
            }
            Write-Host "Installed $binDir\hantra.exe"
            Write-Host ''
            Write-Host 'Start the web portal with: hantra serve'
        } else {
            $setup = Get-Asset 'Hantra-windows-amd64-setup.exe'
            Write-Host 'Installing Hantra'
            $p = Start-Process -FilePath $setup -ArgumentList '/S' -Wait -PassThru
            if ($p.ExitCode -ne 0) { Fail "the installer exited with code $($p.ExitCode)" }
            $exe = Join-Path $env:LOCALAPPDATA 'Programs\Hantra\hantra.exe'
            Write-Host "Installed $exe"
            Write-Host ''
            Write-Host 'Open Hantra from the Start menu. Docker Desktop is needed to build.'
        }
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}

Install-Hantra
