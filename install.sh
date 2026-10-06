#!/bin/bash
set -euo pipefail

BIN_DIR="$HOME/.local/bin"
BINARY_NAME="nop"
# 固定v0.2，比latest稳定
DOWNLOAD_URL="https://gitcode.com/Tomzero-git/nop/releases/download/v0.2/nop"

echo "=== nop 安装脚本 ==="
echo "准备下载 nop 到 ${BIN_DIR}/${BINARY_NAME}"
echo

mkdir -p "${BIN_DIR}"

echo "正在下载..."
curl -fsSL "${DOWNLOAD_URL}" -o "${BIN_DIR}/${BINARY_NAME}"
chmod +x "${BIN_DIR}/${BINARY_NAME}"
echo "✅ 二进制安装完成"
echo

# ========== 重点修改这里：read 从 /dev/tty 读取，解决管道无法交互bug ==========
if ! echo "$PATH" | grep -q "${BIN_DIR}"; then
    read -p "${BIN_DIR} 不在环境变量PATH中，是否自动写入shell配置？(y/N) " resp </dev/tty
    if [[ "${resp,,}" == "y" ]]; then
        # 判断shell
        if [[ "${SHELL}" == *zsh ]]; then
            CONF="$HOME/.zshrc"
        else
            CONF="$HOME/.bashrc"
        fi
        echo "export PATH=\"${BIN_DIR}:\$PATH\"" >> "${CONF}"
        echo "✅ 已写入 ${CONF}"
        echo "💡 生效方式：重新打开终端 或者 source ${CONF}"
    else
        echo "ℹ️  不自动配置PATH，后续需要手动把 ${BIN_DIR} 加入环境变量才能直接使用 nop 命令"
    fi
else
    echo "✅ ${BIN_DIR} 已经在PATH中，无需额外配置"
fi