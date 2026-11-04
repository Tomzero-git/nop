<#
.SYNOPSIS
    nop 安装脚本（Windows）
.DESCRIPTION
    下载对应架构的 nop.exe 到 %LOCALAPPDATA%\nop，并按需把该目录加入用户 PATH。
    不会修改系统级环境变量，不需要管理员权限。
.EXAMPLE
    irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1 | iex
.EXAMPLE
    # 卸载
    & ([scriptblock]::Create((irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1))) uninstall
#>
param(
    [string]$Action = ""
)

$ErrorActionPreference = "Stop"

# ========== 配置 ==========
$Version  = "v0.4"
$BaseUrl  = "https://gitcode.com/Tomzero-git/nop/releases/download/$Version"
$InstallDir = Join-Path $env:LOCALAPPDATA "nop"
$ExePath  = Join-Path $InstallDir "nop.exe"
$NopHome  = Join-Path $env:USERPROFILE ".nop"

if (-not $Action -and $args.Count -gt 0) { $Action = $args[0] }

# ========== 检测架构 ==========
function Get-NopArch {
    $arch = $env:PROCESSOR_ARCHITECTURE
    # 32 位进程跑在 64 位系统上时，PROCESSOR_ARCHITECTURE 是 x86，需要看 PROCESSOR_ARCHITEW6432
    if ($arch -eq "x86" -and $env:PROCESSOR_ARCHITEW6432) {
        $arch = $env:PROCESSOR_ARCHITEW6432
    }
    switch ($arch) {
        "AMD64" { return "amd64" }
        "ARM64" { return "arm64" }
        default {
            Write-Host "⚠️  未识别的架构: $arch，默认尝试 amd64" -ForegroundColor Yellow
            return "amd64"
        }
    }
}

$Arch = Get-NopArch
$DownloadUrl = "$BaseUrl/nop-windows-$Arch.exe"

# ========== 用户 PATH 操作 ==========
function Test-NopInUserPath {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not $userPath) { return $false }
    return ($userPath.Split(';') | Where-Object { $_.TrimEnd('\') -ieq $InstallDir.TrimEnd('\') }).Count -gt 0
}

function Add-NopToUserPath {
    if (Test-NopInUserPath) { return }
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($userPath -and -not $userPath.EndsWith(";")) { $userPath += ";" }
    [Environment]::SetEnvironmentVariable("Path", "$userPath$InstallDir", "User")
    Write-Host "✅ 已把 $InstallDir 加入用户 PATH（新开的终端生效）" -ForegroundColor Green
}

function Remove-NopFromUserPath {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not $userPath) { return }
    $kept = $userPath.Split(';') | Where-Object { $_ -and ($_.TrimEnd('\') -ine $InstallDir.TrimEnd('\')) }
    [Environment]::SetEnvironmentVariable("Path", ($kept -join ";"), "User")
    Write-Host "✅ 已从用户 PATH 移除 $InstallDir" -ForegroundColor Green
}

# ========== uninstall 分支 ==========
if ($Action -eq "uninstall") {
    Write-Host "=== nop 卸载 ===" -ForegroundColor Cyan
    Write-Host ""

    if (Test-Path $ExePath) {
        Remove-Item $ExePath -Force
        Write-Host "✅ 已删除 $ExePath" -ForegroundColor Green
    } else {
        Write-Host "ℹ️  $ExePath 不存在，跳过" -ForegroundColor DarkGray
    }

    $resp = Read-Host "是否删除 $NopHome 目录（包含所有已安装版本和配置）？(y/N)"
    if ($resp -match '^(y|yes)$') {
        if (Test-Path $NopHome) {
            Remove-Item $NopHome -Recurse -Force
            Write-Host "✅ 已删除 $NopHome" -ForegroundColor Green
        } else {
            Write-Host "ℹ️  $NopHome 不存在，跳过" -ForegroundColor DarkGray
        }
    } else {
        Write-Host "ℹ️  保留 $NopHome（已安装的版本未删除）" -ForegroundColor DarkGray
    }

    $resp = Read-Host "是否从用户 PATH 中移除 $InstallDir？(y/N)"
    if ($resp -match '^(y|yes)$') {
        Remove-NopFromUserPath
    } else {
        Write-Host "ℹ️  保留 PATH 配置，可手动在「环境变量」里移除" -ForegroundColor DarkGray
    }

    Write-Host ""
    Write-Host "✅ 卸载完成" -ForegroundColor Green
    return
}

# ========== 安装分支 ==========
Write-Host "=== nop 安装脚本 ===" -ForegroundColor Cyan
Write-Host "操作系统: Windows ($env:PROCESSOR_ARCHITECTURE)"
Write-Host "架构: $Arch"
Write-Host "下载地址: $DownloadUrl"
Write-Host ""

if (-not (Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
}

# 下载到临时文件后替换，避免覆盖正在运行的二进制时报文件占用
$tmp = Join-Path $env:TEMP ("nop-" + [guid]::NewGuid().ToString() + ".exe")
Write-Host "正在下载..."
$oldProgress = $ProgressPreference
$ProgressPreference = "SilentlyContinue"   # 关闭进度条，Invoke-WebRequest 在有进度条时极慢
try {
    Invoke-WebRequest -Uri $DownloadUrl -OutFile $tmp -UseBasicParsing
} catch {
    $ProgressPreference = $oldProgress
    Remove-Item $tmp -Force -ErrorAction SilentlyContinue
    Write-Host "❌ 下载失败：$_" -ForegroundColor Red
    Write-Host "   请检查网络，或确认以下地址可访问："
    Write-Host "   $DownloadUrl"
    return
}
$ProgressPreference = $oldProgress

# 简单自检：拿到的必须是 PE 文件（MZ 开头），避免把错误页写进 nop.exe
$bytes = [System.IO.File]::ReadAllBytes($tmp)
if ($bytes.Length -lt 2 -or $bytes[0] -ne 0x4D -or $bytes[1] -ne 0x5A) {
    Remove-Item $tmp -Force -ErrorAction SilentlyContinue
    Write-Host "❌ 下载内容不是可执行文件（可能是重定向页面或网络拦截）" -ForegroundColor Red
    return
}

Move-Item $tmp $ExePath -Force
Write-Host "✅ 二进制安装完成: $ExePath" -ForegroundColor Green
Write-Host ""

# ========== PATH 配置（用户选择，不改系统变量、不碰 shell 配置文件） ==========
if (-not (Test-NopInUserPath)) {
    $resp = Read-Host "$InstallDir 不在用户 PATH 中，是否自动加入？(y/N)"
    if ($resp -match '^(y|yes)$') {
        Add-NopToUserPath
    } else {
        Write-Host "ℹ️  未修改 PATH，后续把 $InstallDir 手动加入环境变量即可" -ForegroundColor DarkGray
    }
} else {
    Write-Host "✅ $InstallDir 已在用户 PATH 中，无需配置" -ForegroundColor Green
}

Write-Host ""
Write-Host "🎉 安装完成！新开一个终端后运行:"
Write-Host "   nop --version" -ForegroundColor Cyan
Write-Host ""
Write-Host "提示：nop global 在 Windows 上使用 mklink /D 创建目录符号链接，" -ForegroundColor DarkGray
Write-Host "      需要管理员权限，或在「设置 → 系统 → 开发者选项」中开启「开发者模式」。" -ForegroundColor DarkGray
Write-Host "      不想动链接也能用：nop exec <command> 只在子进程里注入版本。" -ForegroundColor DarkGray
