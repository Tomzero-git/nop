package main

/*
i18n.go —— 国际化层
只保留中文（zh）和英文（en）两种语言。
如需新增语言：① messages 里加栏 ② normalizeLangCode 加 case ③ say/sayErr 加分支
*/

import (
	"errors"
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
	"list_mark_local": {
		"zh": "  (local)",
		"en": "  (local)",
	},
	"list_mark_both": {
		"zh": "  (global, local)",
		"en": "  (global, local)",
	},
	"list_project_file": {
		"zh": "  项目声明：%s\n",
		"en": "  Project file: %s\n",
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
	"cache_scope_all": {
		"zh": "全部语言的已安装版本",
		"en": "all installed versions of every language",
	},
	"cache_scope_lang": {
		"zh": "%s 的全部已安装版本",
		"en": "all installed %s versions",
	},
	"cache_clean_warn": {
		"zh": "⚠️  即将清空 %s（%s），释放约 %s\n",
		"en": "⚠️  About to clear %s (%s), freeing ~%s\n",
	},
	"cache_clean_confirm": {
		"zh": "确认清空？此操作不可恢复",
		"en": "Confirm clear? This cannot be undone",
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
		"zh": "缓存根目录：%s\n\n",
		"en": "Cache root: %s\n\n",
	},
	"cache_list_columns": {
		"zh": "语言",
		"en": "Language",
	},
	"cache_list_size": {
		"zh": "占用空间",
		"en": "Size",
	},
	"cache_list_versions": {
		"zh": "版本数",
		"en": "Count",
	},
	"cache_list_row": {
		"zh": "  %s%s%s\n",
		"en": "  %s%s%s\n",
	},
	"cache_count": {
		"zh": "%d 个",
		"en": "%d",
	},
	"cache_list_separator": {
		"zh": "  --------------------------------\n",
		"en": "  --------------------------------\n",
	},
	"cache_list_total": {
		"zh": "总计",
		"en": "Total",
	},
	"cache_list_total_row": {
		"zh": "  %s%s\n",
		"en": "  %s%s\n",
	},
	"cache_list_none": {
		"zh": "暂无任何缓存版本\n",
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
		"en": "Usage: nop cache <clean|list> [lang] [-y]\n",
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
		"zh": "不支持的语言：%s（支持：%s）\n",
		"en": "Unsupported language: %s (supported: %s)\n",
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
	"err_platform": {
		"zh": "不支持的平台：%s/%s（nop v0.4 支持 linux / darwin / windows on amd64 / arm64）\n",
		"en": "Unsupported platform: %s/%s (nop v0.4 supports linux / darwin / windows on amd64 / arm64)\n",
	},
	"err_unsupported_dist": {
		"zh": "不支持的 JDK 发行版：%s（可选：%s）\n",
		"en": "Unsupported JDK distribution: %s (available: %s)\n",
	},
	"err_no_runtime": {
		"zh": "安装完成但未找到可执行文件：%s（已尝试：%s）\n",
		"en": "Installation completed but no executable found: %s (tried: %s)\n",
	},

	"local_no_file": {
		"zh": "当前目录及上层未找到 %s\n",
		"en": "No %s found in this directory or any parent\n",
	},
	"local_no_file_hint": {
		"zh": "提示：nop local <lang> <version> 会在当前目录创建 %s\n",
		"en": "Hint: nop local <lang> <version> creates %s here\n",
	},
	"local_file_header": {
		"zh": "项目文件：%s\n",
		"en": "Project file: %s\n",
	},
	"local_empty": {
		"zh": "  （还没有任何版本声明）\n",
		"en": "  (no version declared yet)\n",
	},
	"local_mark_missing": {
		"zh": "(未安装)",
		"en": "(not installed)",
	},
	"local_set_ok": {
		"zh": "✅ 已写入项目声明：%s %s → %s\n",
		"en": "✅ Project pinned: %s %s → %s\n",
	},
	"local_unset_ok": {
		"zh": "✅ 已移除项目声明：%s（%s）\n",
		"en": "✅ Project pin removed: %s (%s)\n",
	},
	"local_unset_none": {
		"zh": "%s 没有项目级声明，无需移除\n",
		"en": "%s has no project-level pin, nothing to remove\n",
	},
	"local_query_absent": {
		"zh": "%s 未在项目声明中指定，将回退到全局版本\n",
		"en": "%s is not pinned in this project, falls back to the global version\n",
	},
	"local_query_ok": {
		"zh": "%s = %s（%s）\n",
		"en": "%s = %s (%s)\n",
	},
	"local_install_hint": {
		"zh": "   该版本尚未安装：nop install %s %s\n",
		"en": "   This version is not installed yet: nop install %s %s\n",
	},
	"local_exec_hint": {
		"zh": "   在项目里生效：nop exec（开子 shell）或 nop exec <command>\n",
		"en": "   Apply it in this project: nop exec (subshell) or nop exec <command>\n",
	},

	// ---------- 子进程隔离（nop exec） ----------
	"exec_project": {
		"zh": "→ 项目：%s\n",
		"en": "→ Project: %s\n",
	},
	"exec_banner": {
		"zh": "→ 子进程运行时：\n",
		"en": "→ Subprocess runtimes:\n",
	},
	"exec_line": {
		"zh": "   %s%s %s\n",
		"en": "   %s%s %s\n",
	},
	"exec_source_local": {
		"zh": "(local .nop.toml)",
		"en": "(local .nop.toml)",
	},
	"exec_source_global": {
		"zh": "(global)",
		"en": "(global)",
	},
	"exec_shell": {
		"zh": "→ PATH 已临时注入，进入子 shell：%s（exit 退出，父环境不受影响）\n",
		"en": "→ PATH injected, entering subshell: %s (exit to leave, parent env untouched)\n",
	},

	// ---------- 模糊版本号 ----------
	"fuzzy_resolved": {
		"zh": "→ 版本 %s 解析为 %s\n",
		"en": "→ Version %s resolved to %s\n",
	},
	"fuzzy_pick": {
		"zh": "→ %s 匹配到已安装版本 %s\n",
		"en": "→ %s matched installed version %s\n",
	},
	"fuzzy_multi_match": {
		"zh": "ℹ️  匹配到多个已安装版本：%s，使用最高的 %s\n",
		"en": "ℹ️  Multiple installed versions match: %s, using the highest: %s\n",
	},
	"err_fuzzy_no_installed": {
		"zh": "%s 没有匹配 \"%s\" 的已安装版本；当前已安装：%s\n",
		"en": "%s has no installed version matching \"%s\"; installed: %s\n",
	},
	"fuzzy_none": {
		"zh": "无",
		"en": "none",
	},
	"err_fuzzy_unsupported": {
		"zh": "%s 不支持模糊版本号，请写完整版本号\n",
		"en": "Fuzzy versions are not supported for %s, please specify a full version\n",
	},
	"err_fuzzy_query": {
		"zh": "查询版本索引失败：%s（%v）\n",
		"en": "Failed to query the version index: %s (%v)\n",
	},
	"err_fuzzy_parse": {
		"zh": "解析版本索引失败：%s（%v）\n",
		"en": "Failed to parse the version index: %s (%v)\n",
	},
	"err_fuzzy_no_match": {
		"zh": "找不到匹配 %s 的版本（%s）\n",
		"en": "No version matching %s found (%s)\n",
	},

	// ---------- 版本信息 ----------
	"version_info": {
		"zh": "v%s %s %s\n",
		"en": "v%s %s %s\n",
	},

	// ---------- 安装：分支与错误 ----------
	"install_msi": {
		"zh": "→ 正在静默安装 MSI 到：%s\n",
		"en": "→ Installing MSI silently to: %s\n",
	},
	"install_python_src_download": {
		"zh": "→ 正在下载 CPython 源码：%s\n",
		"en": "→ Downloading CPython source: %s\n",
	},
	"install_python_src_extract": {
		"zh": "→ 正在解压源码\n",
		"en": "→ Extracting source\n",
	},
	"err_artifact_flow": {
		"zh": "语言 %s 不走预编译包安装流程\n",
		"en": "Language %s does not use the prebuilt package flow\n",
	},
	"err_zulu_query": {
		"zh": "查询 Azul Zulu 下载地址失败：%v\n",
		"en": "Failed to query Azul Zulu download URL: %v\n",
	},
	"err_zulu_parse": {
		"zh": "解析 Azul Zulu 返回结果失败：%v\n",
		"en": "Failed to parse Azul Zulu response: %v\n",
	},
	"err_zulu_no_bundle": {
		"zh": "Azul Zulu 未提供 JDK %s 的安装包下载地址\n",
		"en": "Azul Zulu provides no download for JDK %s\n",
	},
	"err_deploy": {
		"zh": "部署到 versions 目录失败：%v\n",
		"en": "Failed to deploy into versions directory: %v\n",
	},
	"err_rust_layout": {
		"zh": "Rust 发行包结构异常，缺少 install.sh：%s\n",
		"en": "Malformed Rust package, install.sh missing: %s\n",
	},
	"err_rust_script": {
		"zh": "Rust 安装脚本执行失败：%v\n",
		"en": "Rust install script failed: %v\n",
	},
	"err_msi_fail": {
		"zh": "MSI 安装失败：%v\n",
		"en": "MSI installation failed: %v\n",
	},
	"err_msi_no_binary": {
		"zh": "MSI 安装后未找到可执行文件：%s\n",
		"en": "No executable found after MSI install: %s\n",
	},
	"err_src_layout": {
		"zh": "源码目录结构异常：%s\n",
		"en": "Malformed source directory: %s\n",
	},
	"err_configure": {
		"zh": "configure 失败：%v\n",
		"en": "configure failed: %v\n",
	},
	"err_make": {
		"zh": "make 失败：%v\n",
		"en": "make failed: %v\n",
	},
	"err_make_install": {
		"zh": "make install 失败：%v\n",
		"en": "make install failed: %v\n",
	},
	"err_verify_binary": {
		"zh": "可执行文件校验失败：%v\n输出：%s\n",
		"en": "Binary verification failed: %v\nOutput: %s\n",
	},

	// ---------- Windows Python（独立发行包） ----------
	"python_win_title": {
		"zh": "===== Python Windows 安装说明 =====\n",
		"en": "===== Python on Windows =====\n",
	},
	"python_win_note1": {
		"zh": "· Windows 不做源码编译，使用 CPython 官方独立发行包（python-build-standalone）\n",
		"en": "· No source build on Windows; uses CPython standalone build (python-build-standalone)\n",
	},
	"python_win_note2": {
		"zh": "· 解压即用，不依赖 MSVC / Visual Studio\n",
		"en": "· Extract and run, no MSVC / Visual Studio required\n",
	},
	"python_win_footer": {
		"zh": "==================================\n",
		"en": "==================================\n",
	},
	"python_win_query": {
		"zh": "→ 正在查询最新发布信息\n",
		"en": "→ Querying latest release\n",
	},
	"err_pbs_query": {
		"zh": "查询 CPython 独立发行包失败（需能访问 GitHub API）：%v\n",
		"en": "Failed to query CPython standalone builds (GitHub API required): %v\n",
	},
	"err_pbs_parse": {
		"zh": "解析发布信息失败：%v\n",
		"en": "Failed to parse release info: %v\n",
	},
	"err_pbs_no_asset": {
		"zh": "未在最新发布中找到 CPython %s 的 Windows 包（目标：%s）\n",
		"en": "No Windows build of CPython %s in the latest release (target: %s)\n",
	},
	"err_pbs_no_triple": {
		"zh": "当前平台缺少 Python 独立发行包的目标三元组\n",
		"en": "Python standalone target triple unknown for this platform\n",
	},

	// ---------- 下载 / 校验错误 ----------
	"download_progress": {
		"zh": "\r→ 下载进度：%.1f%% (%s / %s)    ",
		"en": "\r→ Downloading: %.1f%% (%s / %s)    ",
	},
	"download_progress_unknown": {
		"zh": "\r→ 已下载：%s    ",
		"en": "\r→ Downloaded: %s    ",
	},
	"err_checksum_fetch": {
		"zh": "拉取校验文件失败：%v\n",
		"en": "Failed to fetch checksum file: %v\n",
	},
	"err_checksum_notfound": {
		"zh": "在校验文件中找不到 %s\n",
		"en": "Checksum for %s not found in checksum file\n",
	},
	"err_hash_calc": {
		"zh": "计算本地文件哈希失败：%v\n",
		"en": "Failed to hash local file: %v\n",
	},
	"err_hash_mismatch": {
		"zh": "哈希校验不匹配！预期:%s 本地:%s\n",
		"en": "Checksum mismatch! expected: %s local: %s\n",
	},
	"err_abs_path": {
		"zh": "非法绝对路径：%s\n",
		"en": "Illegal absolute path: %s\n",
	},
	"err_illegal_path": {
		"zh": "非法路径：%s\n",
		"en": "Illegal path: %s\n",
	},

	// ---------- 缓存删除错误 ----------
	"cache_clean_noninteractive": {
		"zh": "当前不是交互终端，请显式加 -y / --yes 确认清理（CI 推荐：nop cache clean%s -y）\n",
		"en": "Not an interactive terminal; pass -y / --yes to confirm (CI: nop cache clean%s -y)\n",
	},
	"cache_clean_item_fail": {
		"zh": "⚠️ 清理失败：%s\n",
		"en": "⚠️ Cleanup failed: %s\n",
	},
	"err_cache_clean_partial": {
		"zh": "部分清理失败，已成功删除的条目不受影响\n",
		"en": "Partial cleanup failed; already removed entries are unaffected\n",
	},
	"err_remove_fail": {
		"zh": "删除失败：%v\n",
		"en": "Delete failed: %v\n",
	},
	"err_platform_short": {
		"zh": "当前系统不支持 Python 源码编译\n",
		"en": "Python source build is not supported on this system\n",
	},
	"err_toolchain_missing": {
		"zh": "编译工具链缺失：%s\n",
		"en": "Build toolchain missing: %s\n",
	},

	// ---------- Windows 链接 ----------
	"err_link_privilege": {
		"zh": "创建符号链接失败：%v\n%s\n提示：Windows 创建符号链接需要管理员权限，或在「设置 → 系统 → 开发者选项」中开启「开发者模式」\n",
		"en": "Failed to create symlink: %v\n%s\nHint: Windows requires admin rights, or enable Developer Mode in Settings → System → For developers\n",
	},
	"err_link_create": {
		"zh": "创建符号链接失败：%v\n提示：请以管理员身份运行，或开启「开发者模式」\n",
		"en": "Failed to create symlink: %v\nHint: run as administrator, or enable Developer Mode\n",
	},

	// ---------- 项目声明 / exec 错误 ----------
	"err_write_project": {
		"zh": "写入 %s 失败：%v\n",
		"en": "Failed to write %s: %v\n",
	},
	"err_usage_local_unset": {
		"zh": "用法：nop local <lang> --unset\n",
		"en": "Usage: nop local <lang> --unset\n",
	},
	"err_local_unset_conflict": {
		"zh": "--unset 与版本号不能同时使用\n",
		"en": "--unset cannot be combined with a version\n",
	},
	"err_exec_no_runtime": {
		"zh": "未找到任何可用的运行时版本：请先 nop install <lang> <version>，或用 nop local 声明项目版本\n",
		"en": "No usable runtime found: run nop install <lang> <version>, or pin versions with nop local\n",
	},
	"err_exec_setpath": {
		"zh": "设置 PATH 失败：%v\n",
		"en": "Failed to set PATH: %v\n",
	},
	"err_exec_pinned_missing": {
		"zh": "项目声明的 %s %s 尚未安装，请先执行：nop install %s %s\n",
		"en": "Project pins %s %s but it is not installed; run: nop install %s %s\n",
	},
	"err_exec_notfound": {
		"zh": "找不到命令：%s（nop exec 只注入了运行时 PATH）\n",
		"en": "Command not found: %s (nop exec only injects runtime PATH)\n",
	},
	"err_exec_run": {
		"zh": "执行 %s 失败：%v\n",
		"en": "Failed to run %s: %v\n",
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

// sayText 返回某条消息的格式化结果（不打印），
// 用于需要把文案嵌进表格/对齐输出的场景。
func sayText(key string, args ...any) string {
	if v, ok := messages[key][lang]; ok {
		return fmt.Sprintf(v, args...)
	}
	if v, ok := messages[key]["en"]; ok {
		return fmt.Sprintf(v, args...)
	}
	return "[" + lang + "] " + key
}

// ============================================================
// 可本地化的 error
// ============================================================
// 命令内部只返回「消息键 + 参数」，真正的中文/英文在 main 打印时才决定。
// 这样错误文案和普通输出走同一张消息表，不会出现一半中文硬编码、一半走 i18n 的情况。
type nopError struct {
	key  string
	args []any
}

func (e *nopError) Error() string {
	return strings.TrimRight(sayText(e.key, e.args...), "\n")
}

// errf 构造一条待本地化的错误
func errf(key string, args ...any) error {
	return &nopError{key: key, args: args}
}

// errText 把 error 转成当前语言的文案；非 nopError 保持原样。
// 末尾换行统一去掉，由调用方决定换行，避免出现空行。
func errText(err error) string {
	var ne *nopError
	if errors.As(err, &ne) {
		return strings.TrimRight(sayText(ne.key, ne.args...), "\n")
	}
	return strings.TrimRight(err.Error(), "\n")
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
