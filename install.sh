#!/usr/bin/env bash
set -euo pipefail

BIN_DIR="$HOME/.local/bin"
BINARY_NAME="nop"
ARCH="$(uname -m)"

if [[ "$ARCH" != "x86_64" ]]; then
  echo "❌ 当前仅支持 x86_64 Linux"
  exit 1
fi

mkdir -p "${BIN_DIR}"

# 后续替换为你的GitCode release地址
DOWNLOAD_URL="https://gitcode.com/Tomzero-git/nop/releases/latest/download/nop"

echo "=== nop 安装脚本 ==="
echo "准备下载 nop 到 ${BIN_DIR}/${BINARY_NAME}"
echo

echo "正在下载..."
curl -fsSL "${DOWNLOAD_URL}" -o "${BIN_DIR}/${BINARY_NAME}"
chmod +x "${BIN_DIR}/${BINARY_NAME}"

echo "✅ 二进制安装完成"
echo

if ! echo ":$PATH:" | grep -q ":$BIN_DIR:"; then
  read -p "⚠️  $BIN_DIR 不在环境变量PATH中，是否自动写入shell配置？(y/N) " resp
  if [[ "${resp,,}" == "y" ]]; then
    if [[ "$SHELL" == */zsh ]]; then
      CONFIG="$HOME/.zshrc"
    else
      CONFIG="$HOME/.bashrc"
    fi
    echo >> "$CONFIG"
    echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$CONFIG"
    echo "✅ 已写入 $CONFIG"
    echo "ℹ️  生效方式：重新打开终端 或者 source $CONFIG"
  else
    echo "ℹ️  你选择不修改PATH，后续需要手动把 $BIN_DIR 加入环境变量才能直接使用 nop 命令"
  fi
else
  echo "✅ $BIN_DIR 已经在PATH中，无需额外配置"
fi

echo
echo "🎉 nop 安装完成！"
echo "运行 nop help 查看使用文档"