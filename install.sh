#!/bin/bash
set -euo pipefail

BIN_DIR="$HOME/.local/bin"
BINARY_NAME="nop"
DOWNLOAD_URL="https://gitcode.com/Tomzero-git/nop/releases/download/v0.2/nop"

echo "=== nop 安装脚本 ==="
echo "准备下载 nop 到 ${BIN_DIR}/${BINARY_NAME}"
echo

mkdir -p "${BIN_DIR}"

# ========== 架构提示（暂不阻断，仅警告） ==========
ARCH="$(uname -m)"
if [[ "$ARCH" != "x86_64" ]]; then
    echo "⚠️  当前 release 仅提供 x86_64 二进制，检测到 ${ARCH}，可能无法运行"
    if [[ -r /dev/tty ]]; then
        read -p "继续安装？(y/N) " resp </dev/tty || resp="n"
        [[ "${resp,,}" == "y" ]] || { echo "已取消"; exit 0; }
    fi
fi

# ========== 下载到临时文件后 mv，避免覆盖正在运行的二进制时报 Text file busy ==========
echo "正在下载..."
TMP="$(mktemp)"
if ! curl -fsSL "${DOWNLOAD_URL}" -o "${TMP}"; then
    rm -f "${TMP}"
    echo "❌ 下载失败，请检查网络或确认 ${DOWNLOAD_URL} 可访问"
    exit 1
fi
chmod +x "${TMP}"
mv "${TMP}" "${BIN_DIR}/${BINARY_NAME}"
echo "✅ 二进制安装完成"
echo

# ========== PATH 配置（用户选择，精确匹配避免子串误判） ==========
case ":$PATH:" in
    *":${BIN_DIR}:"*)
        echo "✅ ${BIN_DIR} 已经在 PATH 中，无需额外配置"
        ;;
    *)
        resp="n"
        # curl | bash 场景下 stdin 是管道，必须从 /dev/tty 读；
        # 无 tty 环境（CI/Docker）read 会失败，兜底为 n
        if [[ -r /dev/tty ]]; then
            read -p "${BIN_DIR} 不在环境变量PATH中，是否自动写入shell配置？(y/N) " resp </dev/tty || resp="n"
        fi
        if [[ "${resp,,}" == "y" ]]; then
            # 判断shell
            if [[ "${SHELL}" == *zsh ]]; then
                CONF="$HOME/.zshrc"
            else
                CONF="$HOME/.bashrc"
            fi
            # 若原文件末尾无换行，先补一个，避免 export 拼到上一行尾部
            if [[ -s "${CONF}" ]] && [[ "$(tail -c1 "${CONF}" | wc -l)" -eq 0 ]]; then
                echo "" >> "${CONF}"
            fi
            echo "export PATH=\"${BIN_DIR}:\$PATH\"" >> "${CONF}"
            echo "✅ 已写入 ${CONF}"
            echo "💡 生效方式：重新打开终端 或者 source ${CONF}"
        else
            echo "ℹ️  不自动配置PATH，后续需要手动把 ${BIN_DIR} 加入环境变量才能直接使用 nop 命令"
        fi
        ;;
esac