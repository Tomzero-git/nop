#!/bin/bash
set -euo pipefail

# ========== 配置 ==========
BIN_DIR="$HOME/.local/bin"
BINARY_NAME="nop"
VERSION="v0.4"
BASE_URL="https://gitcode.com/Tomzero-git/nop/releases/download/${VERSION}"

# ========== 检测 OS ==========
RAW_OS="$(uname -s)"
case "${RAW_OS}" in
  Linux*)   OS="linux" ;;
  Darwin*)  OS="darwin" ;;
  MINGW*|MSYS*|CYGWIN*|Windows_NT*)
    echo "❌ 检测到 Windows 环境（Git Bash / MSYS2 / Cygwin）"
    echo "   Windows 请改用 PowerShell 安装脚本："
    echo "   irm ${BASE_URL}/install.ps1 -OutFile \$env:TEMP\\install-nop.ps1"
    echo "   powershell -ExecutionPolicy Bypass -File \$env:TEMP\\install-nop.ps1"
    exit 1
    ;;
  *)
    echo "❌ 不支持的操作系统: ${RAW_OS}"
    echo "   目前仅支持 Linux、macOS 和 Windows（Windows 请用 install.ps1）"
    exit 1
    ;;
esac

# ========== 检测架构 ==========
RAW_ARCH="$(uname -m)"
case "${RAW_ARCH}" in
  x86_64)   ARCH="amd64" ;;
  aarch64)  ARCH="arm64" ;;
  arm64)    ARCH="arm64" ;;
  *)
    echo "⚠️  未识别的架构: ${RAW_ARCH}"
    echo "   默认尝试 amd64，可能无法运行"
    ARCH="amd64"
    ;;
esac

DOWNLOAD_URL="${BASE_URL}/nop-${OS}-${ARCH}"

# ========== uninstall 分支 ==========
if [[ "${1:-}" == "uninstall" ]]; then
  echo "=== nop 卸载 ==="
  echo

  # 删除二进制
  if [[ -f "${BIN_DIR}/${BINARY_NAME}" ]]; then
    rm -f "${BIN_DIR}/${BINARY_NAME}"
    echo "✅ 已删除 ${BIN_DIR}/${BINARY_NAME}"
  else
    echo "ℹ️  ${BIN_DIR}/${BINARY_NAME} 不存在，跳过"
  fi

  # 询问是否清理 ~/.nop
  resp="n"
  if [[ -r /dev/tty ]]; then
    read -p "是否删除 ~/.nop 目录（包含所有已安装版本和配置）？(y/N) " resp </dev/tty || resp="n"
  fi
  if [[ "${resp,,}" == "y" ]]; then
    if [[ -d "$HOME/.nop" ]]; then
      rm -rf "$HOME/.nop"
      echo "✅ 已删除 ~/.nop"
    else
      echo "ℹ️  ~/.nop 不存在，跳过"
    fi
  else
    echo "ℹ️  保留 ~/.nop 目录（已安装的版本未删除）"
  fi

  # 询问是否移除 PATH 条目
  resp="n"
  if [[ -r /dev/tty ]]; then
    read -p "是否从 shell 配置中移除 PATH 条目？(y/N) " resp </dev/tty || resp="n"
  fi
  if [[ "${resp,,}" == "y" ]]; then
    for CONF in "$HOME/.bashrc" "$HOME/.zshrc"; do
      if [[ -f "${CONF}" ]]; then
        sed -i.bak "/export PATH=\"\$HOME\/.local\/bin:\$PATH\"/d" "${CONF}"
        echo "✅ 已从 ${CONF} 移除 PATH 条目（原文件备份为 ${CONF}.bak）"
      fi
    done
  else
    echo "ℹ️  保留 PATH 配置，可手动编辑 shell 配置文件移除"
  fi

  echo
  echo "✅ 卸载完成"
  exit 0
fi

# ========== 安装分支 ==========
echo "=== nop 安装脚本 ==="
echo "操作系统: ${OS} (${RAW_OS})"
echo "架构: ${ARCH} (${RAW_ARCH})"
echo "下载地址: ${DOWNLOAD_URL}"
echo

mkdir -p "${BIN_DIR}"

# 下载到临时文件后 mv，避免覆盖正在运行的二进制时报 Text file busy
echo "正在下载..."
TMP="$(mktemp)"
if ! curl -fsSL "${DOWNLOAD_URL}" -o "${TMP}"; then
  rm -f "${TMP}"
  echo "❌ 下载失败"
  echo "   请检查网络或确认以下地址可访问:"
  echo "   ${DOWNLOAD_URL}"
  if [[ "${OS}" == "darwin" ]]; then
    echo "   macOS 用户提示：如果 curl 版本过旧，请运行 'brew install curl' 后重试"
  fi
  exit 1
fi

chmod +x "${TMP}"
mv "${TMP}" "${BIN_DIR}/${BINARY_NAME}"
echo "✅ 二进制安装完成: ${BIN_DIR}/${BINARY_NAME}"
echo

# ========== PATH 配置（用户选择，精确匹配避免子串误判） ==========
case ":$PATH:" in
  *":${BIN_DIR}:"*)
    echo "✅ ${BIN_DIR} 已经在 PATH 中，无需额外配置"
    ;;
  *)
    resp="n"
    if [[ -r /dev/tty ]]; then
      read -p "${BIN_DIR} 不在环境变量 PATH 中，是否自动写入 shell 配置？(y/N) " resp </dev/tty || resp="n"
    fi
    if [[ "${resp,,}" == "y" ]]; then
      if [[ "${SHELL}" == *zsh ]]; then
        CONF="$HOME/.zshrc"
      else
        CONF="$HOME/.bashrc"
      fi
      if [[ -s "${CONF}" ]] && [[ "$(tail -c1 "${CONF}" | wc -l)" -eq 0 ]]; then
        echo "" >> "${CONF}"
      fi
      echo "export PATH=\"\$HOME/.local/bin:\$PATH\"" >> "${CONF}"
      echo "✅ 已写入 ${CONF}"
      echo "💡 生效方式：重新打开终端 或者 source ${CONF}"
    else
      echo "ℹ️  不自动配置 PATH，后续需要手动把 ${BIN_DIR} 加入环境变量才能直接使用 nop 命令"
    fi
    ;;
esac

echo
echo "🎉 安装完成！运行以下命令验证:"
echo "   nop --version"
