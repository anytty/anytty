<#
.SYNOPSIS
    AnyTTY Windows 一键干净重装/升级脚本（剔除所有旧版二进制、后台进程、过期 Cloud 凭证与旧缓存，安装最新 100% QUIC 版本）。

.DESCRIPTION
    1. 停止所有正在运行的旧版 anytty / tui2 / anytty-screen-capture / 旧版 anytty-desktop-host 进程；
    2. 清理旧的计划任务（AnyTTY*）与开机自启快捷方式；
    3. 删除旧二进制与过期状态目录（%LOCALAPPDATA%\Programs\AnyTTY、%USERPROFILE%\.local\bin\anytty*、%LOCALAPPDATA%\anytty\remote-v2 等）；
    4. 从本地 zip、自定义 URL 或 GitHub Release 安装新版 anytty.exe、tui2.exe、tui2-shell.exe 及桌面采集组件（若包含）；
    5. 将安装目录加入用户 PATH；
    6. 可选立即执行 Cloud 登录与托管（默认引导登录，传入 -LanOnly 则跳过云端直接纯内网模式）。

.EXAMPLE
    # 使用本地或内网下载好的压缩包一键清理重装并登录 Cloud：
    .\windows-reinstall.ps1 -ZipPath .\anytty-windows-amd64.zip

.EXAMPLE
    # 从指定 HTTP URL 一键清理重装：
    .\windows-reinstall.ps1 -ZipUrl "http://192.168.0.114:8090/anytty-windows-amd64.zip"

.EXAMPLE
    # 仅纯内网使用（不登录云端，自动提示或启动内网 Direct 服务）：
    .\windows-reinstall.ps1 -ZipPath .\anytty-windows-amd64.zip -LanOnly
#>
[CmdletBinding()]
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
$Repository = if ($env:ANYTTY_REPOSITORY) { $env:ANYTTY_REPOSITORY } else { 'anytty/anytty' }

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\AnyTTY\bin'
}

function Write-Step {
    param([string]$Message)
    Write-Host ""
    Write-Host "==> $Message" -ForegroundColor Cyan
}

function Remove-PathIfExists {
    param([string]$Target)
    if ($Target -and (Test-Path -LiteralPath $Target)) {
        Write-Host "    删除: $Target" -ForegroundColor DarkGray
        Remove-Item -LiteralPath $Target -Recurse -Force -ErrorAction SilentlyContinue
    }
}

# 1. 停止所有旧版相关进程
Write-Step "1/6 停止所有旧版 AnyTTY 进程"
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
        Write-Host "    结束进程: $Name ($($Procs.Count) 个)" -ForegroundColor Yellow
        $Procs | Stop-Process -Force -ErrorAction SilentlyContinue
    }
}
Start-Sleep -Milliseconds 800

# 2. 清理旧计划任务与开机启动项
Write-Step "2/6 清理旧计划任务与开机启动项"
try {
    $Tasks = Get-ScheduledTask -TaskName '*anytty*' -ErrorAction SilentlyContinue
    foreach ($Task in $Tasks) {
        Write-Host "    注销计划任务: $($Task.TaskName)" -ForegroundColor Yellow
        Unregister-ScheduledTask -TaskName $Task.TaskName -Confirm:$false -ErrorAction SilentlyContinue
    }
} catch {
    # 无权限或无计划任务模块时忽略
}

$StartupDir = [Environment]::GetFolderPath('Startup')
if ($StartupDir -and (Test-Path -LiteralPath $StartupDir)) {
    Get-ChildItem -LiteralPath $StartupDir -Filter '*anytty*' -ErrorAction SilentlyContinue | ForEach-Object {
        Remove-PathIfExists $_.FullName
    }
}

# 3. 剔除旧版二进制、旧云端登录态、旧配对与端点缓存
Write-Step "3/6 清理旧版安装文件、旧 Cloud 凭证与旧缓存"
$LegacyProgramDir = Split-Path -Parent $InstallDir
if ($LegacyProgramDir -and ($LegacyProgramDir -like '*AnyTTY*')) {
    Remove-PathIfExists $LegacyProgramDir
} else {
    Remove-PathIfExists $InstallDir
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
        Remove-PathIfExists (Join-Path $LegacyLocalBin $LegacyFile)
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

# 删除旧的云端账号登录、设备注册、旧配对凭证与运行态
Remove-PathIfExists $StateDir
Remove-PathIfExists $UnixCompatStateDir
if (-not $KeepConfig) {
    Remove-PathIfExists $ConfigDir
} else {
    # 即使保留 tui-v3.yaml，也清理旧的 endpoints.yaml 避免残留旧 WebRTC 路由
    Remove-PathIfExists (Join-Path $ConfigDir 'endpoints.yaml')
    Remove-PathIfExists (Join-Path $ConfigDir 'endpoints.yaml.lock')
}

# 4. 获取并安装最新版 Windows 二进制
Write-Step "4/6 获取并安装最新版 AnyTTY (100% QUIC)"
$WorkDir = Join-Path ([System.IO.Path]::GetTempPath()) ("anytty-reinstall-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $WorkDir -Force | Out-Null

try {
    $ArchivePath = Join-Path $WorkDir 'anytty-windows.zip'
    if ($ZipPath) {
        $ResolvedZip = (Resolve-Path -LiteralPath $ZipPath).Path
        Write-Host "    使用本地安装包: $ResolvedZip"
        Copy-Item -LiteralPath $ResolvedZip -Destination $ArchivePath -Force
    } elseif ($ZipUrl) {
        Write-Host "    正在下载: $ZipUrl"
        Invoke-WebRequest -UseBasicParsing -Uri $ZipUrl -OutFile $ArchivePath
    } else {
        if (-not $Version) {
            $Version = (Invoke-WebRequest -UseBasicParsing "https://raw.githubusercontent.com/$Repository/main/VERSION").Content.Trim()
        }
        if (-not $Version.StartsWith('v')) {
            $Version = "v$Version"
        }
        $Architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        $ReleaseArch = switch ($Architecture) {
            'X64'   { 'amd64' }
            'Arm64' { 'arm64' }
            default { throw "Unsupported Windows architecture: $Architecture" }
        }
        $ArchiveName = "anytty-$Version-windows-$ReleaseArch.zip"
        $ReleaseBase = if ($env:ANYTTY_RELEASE_BASE_URL) {
            $env:ANYTTY_RELEASE_BASE_URL.TrimEnd('/')
        } else {
            "https://github.com/$Repository/releases/download/$Version"
        }
        $DownloadUri = "$ReleaseBase/$ArchiveName"
        Write-Host "    正在下载 GitHub Release: $DownloadUri"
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
            throw "SHA256SUMS 中未找到 $ArchiveName"
        }
        $Actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $ArchivePath).Hash.ToLowerInvariant()
        if ($Actual -ne $Expected) {
            throw "SHA256 校验失败: expected=$Expected actual=$Actual"
        }
    }

    $ExtractDir = Join-Path $WorkDir 'extracted'
    Expand-Archive -LiteralPath $ArchivePath -DestinationPath $ExtractDir -Force

    $AnyttyExe = Get-ChildItem -LiteralPath $ExtractDir -Filter 'anytty.exe' -Recurse -File | Select-Object -First 1
    if (-not $AnyttyExe) {
        throw "安装包中未找到 anytty.exe"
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
    Write-Host "    已安装到 $InstallDir : $($InstalledFiles -join ', ')" -ForegroundColor Green
} finally {
    Remove-PathIfExists $WorkDir
}

# 5. 更新用户 PATH
Write-Step "5/6 配置用户 PATH"
if (-not $NoModifyPath) {
    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $PathEntries = @($UserPath -split ';' | Where-Object { $_ })
    if (-not ($PathEntries | Where-Object { $_.TrimEnd('\') -ieq $InstallDir.TrimEnd('\') })) {
        $UpdatedPath = (@($PathEntries) + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $UpdatedPath, 'User')
        Write-Host "    已添加 $InstallDir 到用户 PATH（新开终端即可直接使用 anytty）" -ForegroundColor Green
    } else {
        Write-Host "    PATH 已包含 $InstallDir"
    }
    $env:Path = "$InstallDir;$env:Path"
}

$AnyttyBin = Join-Path $InstallDir 'anytty.exe'
$ScreenHelper = Join-Path $InstallDir 'anytty-screen-capture-windows.exe'

# 6. 登录新 Cloud 或提示纯内网启动
Write-Step "6/6 初始化连接"
if ($LanOnly -or $SkipLogin) {
    Write-Host "已跳过云端登录（纯内网模式）。可直接运行以下命令开启本机局域网 Direct QUIC 服务：" -ForegroundColor Green
    if (Test-Path -LiteralPath $ScreenHelper) {
        Write-Host "  anytty access run --route :41121 --desktop-source screen --desktop-screen-helper `"$ScreenHelper`"" -ForegroundColor White
    } else {
        Write-Host "  anytty access run --route :41121" -ForegroundColor White
    }
    Write-Host "然后在另一终端运行 `anytty pair create` 生成二维码/配对码，内网设备无需登录云端即可直连。" -ForegroundColor DarkGray
    exit 0
}

Write-Host "即将登录新版 AnyTTY Cloud 并启用云端托管（按提示完成浏览器授权即可）：" -ForegroundColor Yellow
& $AnyttyBin cloud login
if ($LASTEXITCODE -ne 0) {
    Write-Warning "anytty cloud login 未完成（exit=$LASTEXITCODE），稍后可手动执行: anytty cloud login && anytty cloud enable"
    exit $LASTEXITCODE
}

& $AnyttyBin cloud enable
if ($LASTEXITCODE -ne 0) {
    Write-Warning "anytty cloud enable 未完成（exit=$LASTEXITCODE），稍后可手动执行: anytty cloud enable"
    exit $LASTEXITCODE
}

Write-Host ""
Write-Host "全部完成！如需开启桌面+终端远程访问，请运行：" -ForegroundColor Green
if (Test-Path -LiteralPath $ScreenHelper) {
    Write-Host "  anytty access run --route :41121 --desktop-source screen --desktop-screen-helper `"$ScreenHelper`"" -ForegroundColor White
} else {
    Write-Host "  anytty access run --route :41121" -ForegroundColor White
}
