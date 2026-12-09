# AnyTTY Windows one-click clean reinstall script (100% ASCII for PowerShell 5.1 irm|iex).
# Removes legacy binaries/processes/cloud credentials and installs the latest 100% QUIC build.
param(
    [string]$ZipPath = $env:ANYTTY_ZIP_PATH,
    [string]$ZipUrl = $env:ANYTTY_ZIP_URL,
    [string]$Version = $env:ANYTTY_VERSION,
    [string]$InstallDir = $env:ANYTTY_INSTALL_DIR,
    [switch]$LanOnly,
    [switch]$SkipLogin,
    [switch]$KeepConfig,
    [switch]$NoModifyPath
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
}
$Repository = if ($env:ANYTTY_REPOSITORY) { $env:ANYTTY_REPOSITORY } else { 'anytty/anytty' }

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\AnyTTY\bin'
}

function Write-AnyttyStep {
    param([string]$Message)
    Write-Host ""
    Write-Host "==> $Message" -ForegroundColor Cyan
}

function Remove-AnyttyPath {
    param([string]$Target)
    if ($Target -and (Test-Path -LiteralPath $Target)) {
        Write-Host "    Removing: $Target" -ForegroundColor DarkGray
        Remove-Item -LiteralPath $Target -Recurse -Force -ErrorAction SilentlyContinue
    }
}

# 1. Stop all running AnyTTY processes (including legacy anytty-desktop-host).
Write-AnyttyStep "1/6 Stopping running AnyTTY processes"
$ProcessNames = @(
    'anytty',
    'tui2',
    'tui2-shell',
    'anytty-screen-capture',
    'anytty-screen-capture-windows',
    'anytty-desktop-host'
)
foreach ($Name in $ProcessNames) {
    $Procs = Get-Process -Name $Name -ErrorAction SilentlyContinue
    if ($Procs) {
        Write-Host "    Stopping process: $Name ($($Procs.Count))" -ForegroundColor Yellow
        $Procs | Stop-Process -Force -ErrorAction SilentlyContinue
    }
}
Start-Sleep -Milliseconds 800

# 2. Remove legacy scheduled tasks and startup shortcuts.
Write-AnyttyStep "2/6 Cleaning legacy scheduled tasks and startup entries"
try {
    $Tasks = Get-ScheduledTask -TaskName '*anytty*' -ErrorAction SilentlyContinue
    foreach ($Task in $Tasks) {
        Write-Host "    Unregistering scheduled task: $($Task.TaskName)" -ForegroundColor Yellow
        Unregister-ScheduledTask -TaskName $Task.TaskName -Confirm:$false -ErrorAction SilentlyContinue
    }
} catch {
}

$StartupDir = [Environment]::GetFolderPath('Startup')
if ($StartupDir -and (Test-Path -LiteralPath $StartupDir)) {
    Get-ChildItem -LiteralPath $StartupDir -Filter '*anytty*' -ErrorAction SilentlyContinue | ForEach-Object {
        Remove-AnyttyPath $_.FullName
    }
}

# 3. Remove legacy binaries, stale Cloud credentials, and old endpoint routes.
Write-AnyttyStep "3/6 Removing old binaries, stale Cloud credentials, and cache"
$LegacyProgramDir = Split-Path -Parent $InstallDir
if ($LegacyProgramDir -and ($LegacyProgramDir -like '*AnyTTY*')) {
    Remove-AnyttyPath $LegacyProgramDir
} else {
    Remove-AnyttyPath $InstallDir
}

$LegacyLocalBin = Join-Path $env:USERPROFILE '.local\bin'
if (Test-Path -LiteralPath $LegacyLocalBin) {
    foreach ($LegacyFile in @(
        'anytty.exe',
        'tui2.exe',
        'tui2-shell.exe',
        'anytty-screen-capture.exe',
        'anytty-screen-capture-windows.exe',
        'anytty-desktop-host.exe',
        'libpyrowave-shared-1.dll'
    )) {
        Remove-AnyttyPath (Join-Path $LegacyLocalBin $LegacyFile)
    }
}

$StateHome = if ($env:XDG_STATE_HOME -and $env:XDG_STATE_HOME.Trim()) {
    $env:XDG_STATE_HOME.Trim()
} else {
    $env:LOCALAPPDATA
}
$ConfigHome = if ($env:XDG_CONFIG_HOME -and $env:XDG_CONFIG_HOME.Trim()) {
    $env:XDG_CONFIG_HOME.Trim()
} else {
    $env:APPDATA
}

$StateDir = Join-Path $StateHome 'anytty'
$ConfigDir = Join-Path $ConfigHome 'anytty'
$UnixCompatStateDir = Join-Path $env:USERPROFILE '.local\state\anytty'

Remove-AnyttyPath $StateDir
Remove-AnyttyPath $UnixCompatStateDir
if (-not $KeepConfig) {
    Remove-AnyttyPath $ConfigDir
} else {
    Remove-AnyttyPath (Join-Path $ConfigDir 'endpoints.yaml')
    Remove-AnyttyPath (Join-Path $ConfigDir 'endpoints.yaml.lock')
}

# 4. Download and install the latest Windows release (100% QUIC).
Write-AnyttyStep "4/6 Downloading and installing latest AnyTTY (100% QUIC)"
$WorkDir = Join-Path ([System.IO.Path]::GetTempPath()) ("anytty-reinstall-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $WorkDir -Force | Out-Null

try {
    $ArchivePath = Join-Path $WorkDir 'anytty-windows.zip'
    if ($ZipPath) {
        $ResolvedZip = (Resolve-Path -LiteralPath $ZipPath).Path
        Write-Host "    Using local archive: $ResolvedZip"
        Copy-Item -LiteralPath $ResolvedZip -Destination $ArchivePath -Force
    } elseif ($ZipUrl) {
        Write-Host "    Downloading: $ZipUrl"
        Invoke-WebRequest -UseBasicParsing -Uri $ZipUrl -OutFile $ArchivePath
    } else {
        if (-not $Version) {
            $RawVersion = Invoke-RestMethod -UseBasicParsing -Uri "https://raw.githubusercontent.com/$Repository/main/VERSION"
            if ($RawVersion -is [byte[]]) {
                $Version = [System.Text.Encoding]::UTF8.GetString($RawVersion)
            } else {
                $Version = [string]$RawVersion
            }
            $Version = $Version.Trim()
        }
        $Version = ($Version -split '\+')[0].Trim()
        if (-not $Version) {
            throw "Failed to resolve latest AnyTTY version from VERSION file"
        }
        if (-not $Version.StartsWith('v')) {
            $Version = "v$Version"
        }
        $ArchRaw = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
        $ArchUpper = ([string]$ArchRaw).ToUpperInvariant()
        $ReleaseArch = switch ($ArchUpper) {
            'AMD64' { 'amd64' }
            'X64'   { 'amd64' }
            'ARM64' { 'arm64' }
            default { throw "Unsupported Windows architecture: $ArchRaw" }
        }
        $ArchiveName = "anytty-$Version-windows-$ReleaseArch.zip"
        $ReleaseBase = if ($env:ANYTTY_RELEASE_BASE_URL) {
            $env:ANYTTY_RELEASE_BASE_URL.TrimEnd('/')
        } else {
            "https://github.com/$Repository/releases/download/$Version"
        }
        $DownloadUri = "$ReleaseBase/$ArchiveName"
        Write-Host "    Downloading GitHub Release: $DownloadUri"
        Invoke-WebRequest -UseBasicParsing -Uri $DownloadUri -OutFile $ArchivePath

        $ChecksumPath = Join-Path $WorkDir 'SHA256SUMS'
        Invoke-WebRequest -UseBasicParsing -Uri "$ReleaseBase/SHA256SUMS" -OutFile $ChecksumPath
        $Expected = $null
        foreach ($Line in Get-Content -LiteralPath $ChecksumPath) {
            $Match = [regex]::Match($Line, '^([0-9a-fA-F]{64})\s+(.+)$')
            if ($Match.Success -and $Match.Groups[2].Value -eq $ArchiveName) {
                $Expected = $Match.Groups[1].Value.ToLowerInvariant()
                break
            }
        }
        if (-not $Expected) {
            throw "Checksum not found for $ArchiveName"
        }
        $Actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $ArchivePath).Hash.ToLowerInvariant()
        if ($Actual -ne $Expected) {
            throw "SHA256 checksum mismatch: expected=$Expected actual=$Actual"
        }
    }

    $ExtractDir = Join-Path $WorkDir 'extracted'
    Expand-Archive -LiteralPath $ArchivePath -DestinationPath $ExtractDir -Force

    $AnyttyExe = Get-ChildItem -LiteralPath $ExtractDir -Filter 'anytty.exe' -Recurse -File | Select-Object -First 1
    if (-not $AnyttyExe) {
        throw "Archive does not contain anytty.exe"
    }
    $PayloadRoot = $AnyttyExe.Directory.FullName

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $InstalledFiles = @()
    foreach ($BinName in @(
        'anytty.exe',
        'tui2.exe',
        'tui2-shell.exe',
        'anytty-screen-capture-windows.exe',
        'libpyrowave-shared-1.dll'
    )) {
        $Src = Join-Path $PayloadRoot $BinName
        if (Test-Path -LiteralPath $Src -PathType Leaf) {
            Copy-Item -LiteralPath $Src -Destination (Join-Path $InstallDir $BinName) -Force
            $InstalledFiles += $BinName
        }
    }

    $SrcConfig = Join-Path $PayloadRoot 'tui-v3.yaml'
    if (Test-Path -LiteralPath $SrcConfig -PathType Leaf) {
        New-Item -ItemType Directory -Force -Path $ConfigDir | Out-Null
        $DstConfig = Join-Path $ConfigDir 'tui-v3.yaml'
        if (-not (Test-Path -LiteralPath $DstConfig)) {
            Copy-Item -LiteralPath $SrcConfig -Destination $DstConfig -Force
        }
    }
    Write-Host "    Installed to $InstallDir : $($InstalledFiles -join ', ')" -ForegroundColor Green
} finally {
    Remove-AnyttyPath $WorkDir
}

# 5. Update user PATH.
Write-AnyttyStep "5/6 Updating user PATH"
if (-not $NoModifyPath) {
    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $PathEntries = @($UserPath -split ';' | Where-Object { $_ })
    if (-not ($PathEntries | Where-Object { $_.TrimEnd('\') -ieq $InstallDir.TrimEnd('\') })) {
        $UpdatedPath = (@($PathEntries) + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $UpdatedPath, 'User')
        Write-Host "    Added $InstallDir to user PATH (open a new terminal to use anytty anywhere)" -ForegroundColor Green
    } else {
        Write-Host "    PATH already contains $InstallDir"
    }
    $env:Path = "$InstallDir;$env:Path"
}

$AnyttyBin = Join-Path $InstallDir 'anytty.exe'
$ScreenHelper = Join-Path $InstallDir 'anytty-screen-capture-windows.exe'

# 6. Cloud login or LAN-only instructions.
Write-AnyttyStep "6/6 Finishing setup"
if ($LanOnly -or $SkipLogin -or $env:ANYTTY_SKIP_LOGIN) {
    Write-Host "Skipped Cloud login (LAN-only mode). Start Direct QUIC access with:" -ForegroundColor Green
    if (Test-Path -LiteralPath $ScreenHelper) {
        Write-Host "  anytty access run --route :41121 --desktop-source screen --desktop-screen-helper `"$ScreenHelper`"" -ForegroundColor White
    } else {
        Write-Host "  anytty access run --route :41121" -ForegroundColor White
    }
    Write-Host "Then run 'anytty pair create' in another terminal for offline LAN pairing." -ForegroundColor DarkGray
    return
}

Write-Host "Starting Cloud login and device enrollment (follow browser prompt):" -ForegroundColor Yellow
& $AnyttyBin cloud login
if ($LASTEXITCODE -ne 0) {
    Write-Warning "anytty cloud login exited with code $LASTEXITCODE. Retry later: anytty cloud login && anytty cloud enable"
    return
}

& $AnyttyBin cloud enable
if ($LASTEXITCODE -ne 0) {
    Write-Warning "anytty cloud enable exited with code $LASTEXITCODE. Retry later: anytty cloud enable"
    return
}

Write-Host ""
Write-Host "Done! Start remote desktop + terminal access with:" -ForegroundColor Green
if (Test-Path -LiteralPath $ScreenHelper) {
    Write-Host "  anytty access run --route :41121 --desktop-source screen --desktop-screen-helper `"$ScreenHelper`"" -ForegroundColor White
} else {
    Write-Host "  anytty access run --route :41121" -ForegroundColor White
}
