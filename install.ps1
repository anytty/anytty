[CmdletBinding()]
param(
    [string]$Version = $env:ANYTTY_VERSION,
    [string]$InstallDir = $env:ANYTTY_INSTALL_DIR,
    [switch]$NoModifyPath
)

$ErrorActionPreference = 'Stop'
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
}
$Repository = if ($env:ANYTTY_REPOSITORY) { $env:ANYTTY_REPOSITORY } else { 'anytty/anytty' }

function Receive-AnyTTYFile {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Destination
    )

    $Uri = [uri]$Source
    if ($Uri.IsFile) {
        Copy-Item -LiteralPath $Uri.LocalPath -Destination $Destination
        return
    }
    Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $Destination
}

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\AnyTTY\bin'
}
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
if (-not $Version.StartsWith('v')) {
    $Version = "v$Version"
}

$ArchRaw = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$ArchUpper = ([string]$ArchRaw).ToUpperInvariant()
$ReleaseArchitecture = switch ($ArchUpper) {
    'AMD64' { 'amd64' }
    'X64'   { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "Unsupported Windows architecture: $ArchRaw" }
}

$ArchiveBase = "anytty-$Version-windows-$ReleaseArchitecture"
$ArchiveName = "$ArchiveBase.zip"
$ReleaseBase = if ($env:ANYTTY_RELEASE_BASE_URL) {
    $env:ANYTTY_RELEASE_BASE_URL.TrimEnd('/')
} else {
    "https://github.com/$Repository/releases/download/$Version"
}
$WorkDir = Join-Path ([System.IO.Path]::GetTempPath()) ("anytty-install-" + [guid]::NewGuid().ToString('N'))

try {
    New-Item -ItemType Directory -Path $WorkDir | Out-Null
    $ArchivePath = Join-Path $WorkDir $ArchiveName
    $ChecksumPath = Join-Path $WorkDir 'SHA256SUMS'
    Receive-AnyTTYFile -Source "$ReleaseBase/$ArchiveName" -Destination $ArchivePath
    Receive-AnyTTYFile -Source "$ReleaseBase/SHA256SUMS" -Destination $ChecksumPath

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
        throw "Checksum verification failed for $ArchiveName"
    }

    Expand-Archive -LiteralPath $ArchivePath -DestinationPath $WorkDir -Force
    foreach ($BinaryName in @('anytty.exe', 'tui2.exe', 'tui2-shell.exe')) {
        $SourceBinary = Join-Path $WorkDir "$ArchiveBase\$BinaryName"
        if (-not (Test-Path -LiteralPath $SourceBinary -PathType Leaf)) {
            throw "Release archive does not contain $BinaryName"
        }
    }
    $SourceConfig = Join-Path $WorkDir "$ArchiveBase\tui-v3.yaml"
    if (-not (Test-Path -LiteralPath $SourceConfig -PathType Leaf)) {
        throw 'Release archive does not contain tui-v3.yaml'
    }
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    foreach ($ProcName in @('anytty', 'tui2', 'tui2-shell', 'anytty-screen-capture-windows')) {
        Get-Process -Name $ProcName -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    }
    foreach ($BinaryName in @('anytty.exe', 'tui2.exe', 'tui2-shell.exe')) {
        Copy-Item -LiteralPath (Join-Path $WorkDir "$ArchiveBase\$BinaryName") -Destination (Join-Path $InstallDir $BinaryName) -Force
    }
    foreach ($OptionalName in @('anytty-screen-capture-windows.exe', 'libpyrowave-shared-1.dll')) {
        $OptionalSource = Join-Path $WorkDir "$ArchiveBase\$OptionalName"
        if (Test-Path -LiteralPath $OptionalSource -PathType Leaf) {
            Copy-Item -LiteralPath $OptionalSource -Destination (Join-Path $InstallDir $OptionalName) -Force
        }
    }

    $ConfigHome = if ($env:XDG_CONFIG_HOME -and $env:XDG_CONFIG_HOME.Trim()) {
        $env:XDG_CONFIG_HOME.Trim()
    } elseif ($env:APPDATA -and $env:APPDATA.Trim()) {
        $env:APPDATA.Trim()
    } else {
        [Environment]::GetFolderPath('ApplicationData')
    }
    if (-not $ConfigHome) {
        throw 'Could not resolve the user configuration directory'
    }
    $ConfigDir = Join-Path $ConfigHome 'anytty'
    $ConfigPath = Join-Path $ConfigDir 'tui-v3.yaml'
    if (Test-Path -LiteralPath $ConfigPath) {
        $ConfigStatus = "Preserved existing AnyTTY configuration at $ConfigPath"
    } else {
        New-Item -ItemType Directory -Force -Path $ConfigDir | Out-Null
        Copy-Item -LiteralPath $SourceConfig -Destination $ConfigPath
        $ConfigStatus = "Installed recommended AnyTTY configuration to $ConfigPath"
    }
} finally {
    if (Test-Path -LiteralPath $WorkDir) {
        Remove-Item -LiteralPath $WorkDir -Recurse -Force
    }
}

if (-not $NoModifyPath) {
    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $PathEntries = @($UserPath -split ';' | Where-Object { $_ })
    if (-not ($PathEntries | Where-Object { $_.TrimEnd('\') -ieq $InstallDir.TrimEnd('\') })) {
        $UpdatedPath = (@($PathEntries) + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $UpdatedPath, 'User')
        $env:Path = "$InstallDir;$env:Path"
        Write-Host "Added $InstallDir to your user PATH. Open a new terminal to use it everywhere."
    }
}

Write-Host "Installed AnyTTY $Version to $InstallDir (anytty.exe, tui2.exe, tui2-shell.exe)"
Write-Host $ConfigStatus
