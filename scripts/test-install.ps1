$ErrorActionPreference = 'Stop'

$RepositoryRoot = Split-Path -Parent $PSScriptRoot
$WorkDir = Join-Path ([System.IO.Path]::GetTempPath()) ("anytty-install-test-" + [guid]::NewGuid().ToString('N'))
$Version = 'v9.9.9-test'
$Architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
$ReleaseArchitecture = switch ($Architecture) {
    'X64' { 'amd64' }
    'Arm64' { 'arm64' }
    default { throw "Unsupported test architecture: $Architecture" }
}
$ArchiveBase = "anytty-$Version-windows-$ReleaseArchitecture"
$ReleaseDir = Join-Path $WorkDir 'release'
$PackageDir = Join-Path $WorkDir "package\$ArchiveBase"
$InstallDir = Join-Path $WorkDir 'bin'
$ConfigHome = Join-Path $WorkDir 'config'

try {
    New-Item -ItemType Directory -Force -Path $ReleaseDir, $PackageDir | Out-Null
    foreach ($BinaryName in @('anytty.exe', 'tui2.exe', 'tui2-shell.exe')) {
        Set-Content -LiteralPath (Join-Path $PackageDir $BinaryName) -Value "test $BinaryName binary" -NoNewline
    }
    Copy-Item -LiteralPath (Join-Path $RepositoryRoot 'clients\cli\tui-v3.recommended.yaml') -Destination (Join-Path $PackageDir 'tui-v3.yaml')

    $ArchiveName = "$ArchiveBase.zip"
    $ArchivePath = Join-Path $ReleaseDir $ArchiveName
    Compress-Archive -LiteralPath $PackageDir -DestinationPath $ArchivePath
    $Checksum = (Get-FileHash -LiteralPath $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -LiteralPath (Join-Path $ReleaseDir 'SHA256SUMS') -Value "$Checksum  $ArchiveName"

    $env:ANYTTY_VERSION = $Version
    $env:ANYTTY_RELEASE_BASE_URL = ([uri]$ReleaseDir).AbsoluteUri.TrimEnd('/')
    $env:XDG_CONFIG_HOME = $ConfigHome
    & (Join-Path $RepositoryRoot 'install.ps1') -InstallDir $InstallDir -NoModifyPath

    $InstalledConfig = Join-Path $ConfigHome 'anytty\tui-v3.yaml'
    foreach ($BinaryName in @('anytty.exe', 'tui2.exe', 'tui2-shell.exe')) {
        $InstalledBinary = Join-Path $InstallDir $BinaryName
        if ((Get-Content -LiteralPath $InstalledBinary -Raw) -ne "test $BinaryName binary") {
            throw "Installed binary $BinaryName does not match the release archive"
        }
    }
    $InstalledConfigHash = (Get-FileHash -LiteralPath $InstalledConfig -Algorithm SHA256).Hash
    $SourceConfigHash = (Get-FileHash -LiteralPath (Join-Path $PackageDir 'tui-v3.yaml') -Algorithm SHA256).Hash
    if ($InstalledConfigHash -ne $SourceConfigHash) {
        throw 'Recommended configuration does not match the packaged configuration'
    }

    Set-Content -LiteralPath $InstalledConfig -Value "version: 1`ntui:`n  profile: keep-user-config`n"
    & (Join-Path $RepositoryRoot 'install.ps1') -InstallDir $InstallDir -NoModifyPath
    if (-not (Select-String -LiteralPath $InstalledConfig -Pattern 'profile: keep-user-config' -Quiet)) {
        throw 'Existing configuration was overwritten'
    }
} finally {
    Remove-Item Env:ANYTTY_VERSION -ErrorAction SilentlyContinue
    Remove-Item Env:ANYTTY_RELEASE_BASE_URL -ErrorAction SilentlyContinue
    Remove-Item Env:XDG_CONFIG_HOME -ErrorAction SilentlyContinue
    if (Test-Path -LiteralPath $WorkDir) {
        Remove-Item -LiteralPath $WorkDir -Recurse -Force
    }
}
