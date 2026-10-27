package main
/*
i18n.go —— 国际化层
只保留中文（zh）和英文（en）两种语言。
如需新增语言：① messages 里加栏 ② normalizeLangCode 加 case ③ say/sayErr 加分支
*/

import (
	"fmt"
	"os"
	"strings"
)

// lang 当前语言，由 main() 调用 detectLang() 赋值
var lang string

// ============================================================
// 消息表
// ============================================================
var messages = map[string]map[string]string{

	// ---------- 全局 / 版本切换 ----------
	"global_set": {
		"zh": "✅ 已设置全局版本：%s %s\n",
		"en": "✅ Global version set: %s %s\n",
	},
	"global_link": {
		"zh": "   链接：%s --> %s\n",
		"en": "   Link: %s --> %s\n",
	},
	"global_note": {
		"zh": "   说明：仅创建链接，未修改任何 shell 配置文件\n",
		"en": "   Note: symlink only, no shell config was modified\n",
	},
	"global_not_installed": {
		"zh": "%s %s 尚未安装，请先执行：nop install %s %s\n",
		"en": "%s %s is not installed yet, run: nop install %s %s\n",
	},
	"global_link_not_symlink": {
		"zh": "%s 已存在且不是链接，nop 不会覆盖它，请手动处理后重试\n",
		"en": "%s exists and is not a symlink, nop will not overwrite it\n",
	},

	// ---------- 列表 ----------
	"list_none": {
		"zh": "暂无任何已安装版本\n",
		"en": "No versions installed yet\n",
	},
	"list_hint": {
		"zh": "提示：先执行 nop install <lang> <version>（支持：%s）\n",
		"en": "Hint: run nop install <lang> <version> (supported: %s)\n",
	},
	"list_lang_header": {
		"zh": "[%s]\n",
		"en": "[%s]\n",
	},
	"list_version_item": {
		"zh": "  - %s%s\n",
		"en": "  - %s%s\n",
	},
	"list_mark_global": {
		"zh": "  (global)",
		"en": "  (global)",
	},
	"list_mark_broken": {
		"zh": "  (global, 已失效)",
		"en": "  (global, broken)",
	},
	"list_none_for_lang": {
		"zh": "尚未安装任何 %s 版本\n",
		"en": "No %s versions installed yet\n",
	},
	"list_broken_warn": {
		"zh": "⚠️  全局版本 %s %s 已被删除，链接已失效\n",
		"en": "⚠️  Global version %s %s has been removed, link is broken\n",
	},
	"list_reinstall_hint": {
		"zh": "   重新安装：nop install %s %s\n",
		"en": "   Reinstall: nop install %s %s\n",
	},
	"list_switch_hint": {
		"zh": "   或切换到其他已安装版本：nop global %s <version>\n",
		"en": "   Or switch to another version: nop global %s <version>\n",
	},

	// ---------- 删除 ----------
	"remove_warn_global": {
		"zh": "⚠️  当前全局版本就是 %s %s，删除后全局链接会失效\n",
		"en": "⚠️  Current global version is %s %s, removing will break the link\n",
	},
	"remove_confirm": {
		"zh": "继续删除？",
		"en": "Continue removing?",
	},
	"remove_cancelled": {
		"zh": "已取消\n",
		"en": "Cancelled\n",
	},
	"remove_success": {
		"zh": "✅ 已删除 %s %s\n",
		"en": "✅ Removed %s %s\n",
	},
	"remove_note": {
		"zh": "   说明：仅操作 versions 目录，不改动其他任何配置\n",
		"en": "   Note: only versions directory was touched\n",
	},
	"remove_broken_warn": {
		"zh": "⚠️  全局链接 %s 已失效，请重新安装或切换版本\n",
		"en": "⚠️  Global link %s is broken, please reinstall or switch\n",
	},
	"remove_not_installed": {
		"zh": "%s %s 尚未安装，无需删除\n",
		"en": "%s %s is not installed, nothing to remove\n",
	},

	// ---------- 缓存 ----------
	"cache_clean_warn": {
		"zh": "⚠️  即将清空 %s（%s），释放约 %s\n",
		"en": "⚠️  About to clear %s (%s), freeing ~%s\n",
	},
	"cache_clean_confirm": {
		"zh": "确认清空？此操作不可恢复 (y/N) ",
		"en": "Confirm clear? This cannot be undone (y/N) ",
	},
	"cache_clean_cancelled": {
		"zh": "已取消\n",
		"en": "Cancelled\n",
	},
	"cache_clean_success": {
		"zh": "✅ 已清空 %s，释放约 %s\n",
		"en": "✅ Cleared %s, freed ~%s\n",
	},
	"cache_clean_no_dir": {
		"zh": "versions 目录不存在，无需清理\n",
		"en": "versions directory does not exist, nothing to clean\n",
	},
	"cache_clean_no_lang": {
		"zh": "%s 没有已安装版本，无需清理\n",
		"en": "%s has no installed versions, nothing to clean\n",
	},
	"cache_list_header": {
		"zh": "缓存根目录：%s\n\n语言        占用空间        版本数\n------------------------------------\n",
		"en": "Cache root: %s\n\nLanguage      Size              Count\n------------------------------------\n",
	},
	"cache_list_separator": {
		"zh": "  ----------------------------------------\n",
		"en": "  ----------------------------------------\n",
	},
	"cache_list_total": {
		"zh": "总计",
		"en": "Total",
	},
	"cache_list_total_row": {
		"zh": "  %s %s\n",
		"en": "  %s %s\n",
	},
	"cache_list_none": {
		"" : "暂无任何缓存版本\n",
		"en": "No cached versions yet\n",
	},
	"cache_list_no_dir": {
		"zh": "暂无任何缓存，versions 目录不存在\n",
		"en": "No cache yet, versions directory does not exist\n",
	},

	// ---------- 安装 ----------
	"install_exists": {
		"zh": "✅ %s %s 已存在，直接复用本地缓存：%s\n",
		"en": "✅ %s %s already exists, reusing cache: %s\n",
	},
	"install_reinstall_hint": {
		"zh": "   如需重装请先执行：nop remove %s %s\n",
		"en": "   To reinstall, run: nop remove %s %s first\n",
	},
	"install_dist_label": {
		"zh": "→ JDK 发行版：%s\n",
		"en": "→ JDK distribution: %s\n",
	},
	"install_dist_only_java": {
		"zh": "--dist 仅用于选择 java 发行版（当前语言：%s）\n",
		"en": "--dist is only for java distribution (current: %s)\n",
	},
	"install_download": {
		"zh": "→ 正在下载：%s\n",
		"en": "→ Downloading: %s\n",
	},
	"install_extract": {
		"zh": "→ 正在解压到：%s\n",
		"en": "→ Extracting to: %s\n",
	},
	"install_success": {
		"zh": "✅ %s %s 安装完成：%s\n",
		"en": "✅ %s %s installed: %s\n",
	},
	"install_bin_hint": {
		"zh": "   可执行文件目录：%s\n",
		"en": "   Binary directory: %s\n",
	},
	"install_path_hint": {
		"zh": "   nop 不修改任何 shell 配置；如需在终端直接使用，请自行添加：export PATH=\"%s:$PATH\"\n",
		"en": "   nop does not modify shell config; add manually: export PATH=\"%s:$PATH\"\n",
	},
	"install_global_hint": {
		"zh": "💡 设为全局默认：nop global %s %s（软链接切换，不修改任何 shell 配置）\n",
		"en": "💡 Set as global default: nop global %s %s (symlink, no config modified)\n",
	},
	"install_rust_extract": {
		"zh": "→ 正在解压 Rust 独立发行包\n",
		"en": "→ Extracting Rust standalone package\n",
	},
	"install_rust_install": {
		"zh": "→ 正在安装 Rust 到：%s\n",
		"en": "→ Installing Rust to: %s\n",
	},
	"install_python_configure": {
		"zh": "→ 正在执行 ./configure\n",
		"en": "→ Running ./configure\n",
	},
	"install_python_make": {
		"zh": "→ 正在执行 make -j%s（首次编译较慢，请耐心等待）\n",
		"en": "→ Running make -j%s (first build is slow, please wait)\n",
	},
	"install_python_install": {
		"zh": "→ 正在执行 make install\n",
		"en": "→ Running make install\n",
	},
	"install_python_title": {
		"zh": "===== Python 源码编译说明 =====\n",
		"en": "===== Python Source Build Notes =====\n",
	},
	"install_python_note": {
		"zh": "· %s\n",
		"en": "· %s\n",
	},
	"install_python_slow": {
		"zh": "· 首次编译耗时较长（通常 5~20 分钟），结果缓存在 versions 目录，后续直接复用\n",
		"en": "· First build takes 5-20 min, result cached in versions dir for reuse\n",
	},
	"install_python_footer": {
		"zh": "===============================\n",
		"en": "===============================\n",
	},

	// ---------- 校验 / 清理 ----------
	"verify_pass": {
		"zh": "✅ 校验通过：%s\n",
		"en": "✅ Verification passed: %s\n",
	},
	"cleanup_refuse": {
		"zh": "⚠️  拒绝清理可疑目录：%v\n",
		"en": "⚠️  Refused to clean suspicious directory: %v\n",
	},
	"cleanup_start": {
		"zh": "⚠️  安装失败，正在清理半成品目录：%s\n",
		"en": "⚠️  Installation failed, cleaning up: %s\n",
	},
	"cleanup_fail": {
		"zh": "⚠️  清理失败，请手动删除：%s（%v）\n",
		"en": "⚠️  Cleanup failed, delete manually: %s (%v)\n",
	},
	"cleanup_done": {
		"zh": "✅ 半成品已清理，缓存目录保持干净\n",
		"en": "✅ Incomplete build cleaned, cache directory is clean\n",
	},

	// ---------- 哈希校验 ----------
	"checksum_start": {
		"zh": "→ 正在校验 sha256 哈希\n",
		"en": "→ Verifying sha256 checksum\n",
	},
	"checksum_skip": {
		"zh": "ℹ️  上游未提供校验文件，跳过哈希校验（%v）\n",
		"en": "ℹ️  Upstream did not provide checksum file, skipping (%v)\n",
	},
	"checksum_pass": {
		"zh": "✅ sha256 校验通过\n",
		"en": "✅ sha256 checksum verified\n",
	},
	"checksum_no_file": {
		"zh": "ℹ️  该发行版未提供校验文件，跳过哈希校验\n",
		"en": "ℹ️  This distribution provides no checksum file, skipping\n",
	},
	"download_done": {
		"zh": "✅ 下载完成（%s）\n",
		"en": "✅ Download complete (%s)\n",
	},
	"download_fail": {
		"zh": "下载失败，HTTP 状态码：%d（%s）\n",
		"en": "Download failed, HTTP status: %d (%s)\n",
	},
	"fetch_fail": {
		"zh": "拉取失败，HTTP 状态码：%d（%s）\n",
		"en": "Fetch failed, HTTP status: %d (%s)\n",
	},

	// ---------- JDK 选择 ----------
	"jdk_ci_default": {
		"zh": "ℹ️  未检测到交互终端（CI 环境），自动使用默认 JDK 发行版：%s\n",
		"en": "ℹ️  No interactive terminal (CI), auto-using default JDK: %s\n",
	},
	"jdk_select_prompt": {
		"zh": "请选择 JDK 发行版：\n",
		"en": "Select JDK distribution:\n",
	},
	"jdk_menu_item": {
		"zh": "  %s%d) %-28s %s\n",
		"en": "  %s%d) %-28s %s\n",
	},
	"jdk_input_prompt": {
		"zh": "输入序号后回车（默认 1 - %s）：",
		"en": "Enter number (default 1 - %s): ",
	},
	"jdk_use_default": {
		"zh": "→ 使用默认发行版：%s\n",
		"en": "→ Using default distribution: %s\n",
	},
	"jdk_invalid": {
		"zh": "⚠️  无效序号，使用默认发行版：%s\n",
		"en": "⚠️  Invalid selection, using default: %s\n",
	},

	// ---------- 工具链 ----------
	"mac_quarantine": {
		"zh": "→ 清除 macOS 隔离属性：%s\n",
		"en": "→ Clearing macOS quarantine: %s\n",
	},
	"mac_quarantine_fail": {
		"zh": "⚠️  清除隔离属性失败，可手动执行：xattr -cr %s\n   %v %s\n",
		"en": "⚠️  Failed to clear quarantine, run manually: xattr -cr %s\n   %v %s\n",
	},
	"mac_quarantine_ok": {
		"zh": "✅ 隔离属性已清除\n",
		"en": "✅ Quarantine cleared\n",
	},
	"toolchain_missing_title": {
		"zh": "===== 缺少 Python 源码编译工具链 =====\n",
		"en": "===== Missing Python Build Toolchain =====\n",
	},
	"toolchain_missing_list": {
		"zh": "缺失：%s\n",
		"en": "Missing: %s\n",
	},
	"toolchain_mac_hint": {
		"zh": "执行：xcode-select --install\n",
		"en": "Run: xcode-select --install\n",
	},
	"toolchain_deb_hint1": {
		"zh": "Debian / Ubuntu：\n  sudo apt install gcc make zlib1g-dev libssl-dev libbz2-dev libreadline-dev libsqlite3-dev\n",
		"en": "Debian / Ubuntu:\n  sudo apt install gcc make zlib1g-dev libssl-dev libbz2-dev libreadline-dev libsqlite3-dev\n",
	},
	"toolchain_rhel_hint1": {
		"zh": "Rocky / CentOS / RHEL：\n  sudo dnf install gcc make zlib-devel openssl-devel bzip2-devel readline-devel sqlite-devel\n",
		"en": "Rocky / CentOS / RHEL:\n  sudo dnf install gcc make zlib-devel openssl-devel bzip2-devel readline-devel sqlite-devel\n",
	},
	"toolchain_footer": {
		"zh": "======================================\n",
		"en": "======================================\n",
	},

	// ---------- 参数/错误 ----------
	"err_prefix": {
		"zh": "❌ %v\n",
		"en": "❌ %v\n",
	},
	"err_help_hint": {
		"zh": "执行 nop help 查看用法\n",
		"en": "Run 'nop help' for usage\n",
	},
	"err_unknown_cmd": {
		"zh": "未知命令：%s\n",
		"en": "Unknown command: %s\n",
	},
	"err_unknown_cache": {
		"zh": "未知 cache 子命令：%s（可选：clean / list）\n",
		"en": "Unknown cache subcommand: %s (available: clean / list)\n",
	},
	"err_usage_install": {
		"zh": "用法：nop install <lang> <version> [--dist <发行版>]\n",
		"en": "Usage: nop install <lang> <version> [--dist <distribution>]\n",
	},
	"err_usage_global_remove": {
		"zh": "用法：nop %s <lang> <version>\n",
		"en": "Usage: nop %s <lang> <version>\n",
	},
	"err_usage_cache": {
		"zh": "用法：nop cache <clean|list> [lang] [-y]\n",
		"en": "Usage: nop cache <clean|list> [lang> [-y]\n",
	},
	"err_too_many_args": {
		"zh": "参数过多：%s\n",
		"en": "Too many arguments: %s\n",
	},
	"err_dist_needs_value": {
		"zh": "--dist 需要提供参数值\n",
		"en": "--dist requires a value\n",
	},
	"err_unknown_flag": {
		"zh": "未知参数：%s\n",
		"en": "Unknown flag: %s\n",
	},
	"err_root_dir": {
		"zh": "拒绝操作：%s 是 nop 根目录本身\n",
		"en": "Operation denied: %s is the nop root directory itself\n",
	},
	"err_outside_nop": {
		"zh": "拒绝操作 ~/.nop 之外的路径：%s\n",
		"en": "Operation denied on path outside ~/.nop: %s\n",
	},
	"err_unsupported_lang": {
		"zh": "不支持的语言：%s（v0.3 支持：%s）\n",
		"en": "Unsupported language: %s (v0.3 supports: %s)\n",
	},
	"err_empty_version": {
		"zh": "版本号不能为空\n",
		"en": "Version cannot be empty\n",
	},
	"err_invalid_version": {
		"zh": "非法版本号：%s\n",
		"en": "Invalid version: %s\n",
	},
	"err_invalid_version_chars": {
		"zh": "非法版本号：%s（只允许字母、数字和 . _ + -）\n",
		"en": "Invalid version: %s (only letters, numbers and . _ + - allowed)\n",
	},
	"err_not_symlink": {
		"zh": "拒绝删除：%s 不是符号链接\n",
		"en": "Refused to delete: %s is not a symlink\n",
	},
	"err_go_full_version": {
		"zh": "Go 需要完整的版本号，例如 1.23.6（当前输入：%s）\n",
		"en": "Go requires full version, e.g. 1.23.6 (got: %s)\n",
	},
	"err_unsupported_arch": {
		"zh": "不支持的 CPU 架构：%s（nop v0.3 仅支持 amd64 / arm64）\n",
		"en": "Unsupported architecture: %s (nop v0.3 only supports amd64 / arm64)\n",
	},
	"err_unsupported_os": {
		"zh": "不支持的操作系统：%s（nop v0.3 仅支持 linux / darwin）\n",
		"en": "Unsupported OS: %s (nop v0.3 only supports linux / darwin)\n",
	},
	"err_unsupported_dist": {
		"zh": "不支持的 JDK 发行版：%s（可选：%s）\n",
		"en": "Unsupported JDK distribution: %s (available: %s)\n",
	},
	"err_no_runtime": {
		"zh": "安装完成但未找到可执行文件：%s（已尝试：%s）\n",
		"en": "Installation completed but no executable found: %s (tried: %s)\n",
	},

	// ---------- 版本信息 ----------
	"version_info": {
		"zh": "nop v%s %s/%s\n",
		"en": "nop v%s %s/%s\n",
	},
}

// ============================================================
// 语言检测
// ============================================================
func detectLang() string {
	// 1. 显式环境变量最高优先
	if v := os.Getenv("NOP_LANG"); v != "" {
		return normalizeLangCode(v)
	}
	// 2. 读取 ~/.nop/nop.toml 里的 lang 字段
	if home, err := os.UserHomeDir(); err == nil {
		tomlPath := strings.Join([]string{home, ".nop", "nop.toml"}, string(os.PathSeparator))
		if data, err := os.ReadFile(tomlPath); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "lang") && strings.Contains(line, "=") {
					parts := strings.SplitN(line, "=", 2)
					if len(parts) == 2 {
						v := strings.TrimSpace(parts[1])
						v = strings.Trim(v, `"'`)
						if v != "" {
							return normalizeLangCode(v)
						}
					}
				}
			}
		}
	}
	// 3. 回退到系统 locale
	for _, envVar := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := os.Getenv(envVar)
		if v != "" && v != "C" && v != "POSIX" {
			return normalizeLangCode(strings.Split(v, "_")[0])
		}
	}
	return "en"
}

func normalizeLangCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	switch code {
	case "zh", "zh-cn", "zh_cn", "zh-hans", "chinese":
		return "zh"
	case "en", "en-us", "en_us", "en-gb", "english":
		return "en"
	default:
		return "en"
	}
}

// ============================================================
// 输出包装
// ============================================================
func say(key string, args ...any) {
	if lang == "zh" {
		if v, ok := messages[key]["zh"]; ok {
			fmt.Printf(v, args...)
			return
		}
	}
	if lang == "en" {
		if v, ok := messages[key]["en"]; ok {
			fmt.Printf(v, args...)
			return
		}
	}
	fmt.Printf("[%s] %s\n", lang, key)
}

func sayErr(key string, args ...any) {
	if lang == "zh" {
		if v, ok := messages[key]["zh"]; ok {
			fmt.Fprintf(os.Stderr, v, args...)
			return
		}
	}
	if lang == "en" {
		if v, ok := messages[key]["en"]; ok {
			fmt.Fprintf(os.Stderr, v, args...)
			return
		}
	}
	fmt.Fprintf(os.Stderr, "[%s] %s\n", lang, key)
}
