package main

/*
core.go —— 通用命令逻辑层
职责：global / list / remove / cache / help / version 这些与具体语言无关的命令，
以及 ~/.nop 目录布局、路径与版本号校验。
语言专属的安装逻辑在 lang.go，下载解压等文件操作在 util.go，
操作系统差异在 platform.go。
*/

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	nopDirName      = ".nop"
	versionsDirName = "versions"
	currentDirName  = "current"
	tmpDirName      = "tmp"
	stagingSuffix   = ".staging"
)

func nopRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, nopDirName), nil
}

func versionsRoot() (string, error) {
	root, err := nopRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, versionsDirName), nil
}

func langRoot(lang string) (string, error) {
	root, err := nopRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, versionsDirName, lang), nil
}

func versionDir(lang, ver string) (string, error) {
	root, err := nopRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, versionsDirName, lang, ver), nil
}

func currentLink(lang string) (string, error) {
	root, err := nopRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, currentDirName, lang), nil
}

func tmpRoot() (string, error) {
	root, err := nopRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, tmpDirName), nil
}

// ensureInsideNop 删除操作的最后一道闸：路径必须落在 ~/.nop 内部，
// 且不能是 ~/.nop 根目录本身，防止误删用户文件。
// 会解析符号链接，避免软链接指向 ~/.nop 之外时被穿透。
func ensureInsideNop(path string) error {
	root, err := nopRoot()
	if err != nil {
		return err
	}

	// 规范化 root（解析符号链接）
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolved
	}

	// 规范化目标路径（解析符号链接）
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		absPath = resolved
	}

	if absRoot == absPath {
		return errf("err_root_dir", absPath)
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errf("err_outside_nop", absPath)
	}
	return nil
}

// normalizeLang 把用户输入的语言名归一为内部标识，顺带挡住路径穿越
func normalizeLang(lang string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(lang))
	for _, s := range supportedLangs {
		if l == s {
			return l, nil
		}
	}
	return "", errf("err_unsupported_lang", lang, strings.Join(supportedLangs, " / "))
}

// versionPattern 版本号白名单：杜绝 ../ 、绝对路径、空格等路径穿越可能
var versionPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._+-]*$")

func validateVersion(ver string) error {
	if ver == "" {
		return errf("err_empty_version")
	}
	if strings.Contains(ver, "..") {
		return errf("err_invalid_version", ver)
	}
	if !versionPattern.MatchString(ver) {
		return errf("err_invalid_version_chars", ver)
	}
	return nil
}

// ============================================================
// 下载 / 校验 / 解压
// ============================================================
func cmdGlobal(lang, ver string) error {
	lang, err := normalizeLang(lang)
	if err != nil {
		return err
	}
	if err := validateVersion(ver); err != nil {
		return err
	}
	if ver, err = resolveInstalledArg(lang, ver); err != nil {
		return err
	}
	dir, err := versionDir(lang, ver)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errf("global_not_installed", lang, ver, lang, ver)
	}
	link, err := currentLink(lang)
	if err != nil {
		return err
	}
	// 情况1：已是符号链接 → 删除旧链接，准备重建
	// 情况2：已存在但不是链接 → 拒绝覆盖，防止误删用户目录
	// 情况3：不存在（首次设置） → 跳过前两个分支，直接到 createVersionLink
	if isLink(link) {
		if err := removeVersionLink(link); err != nil {
			return err
		}
	} else if _, err := os.Stat(link); err == nil {
		return errf("global_link_not_symlink", link)
	}
	if err := createVersionLink(dir, link); err != nil {
		return err
	}
	say("global_set", lang, ver)
	say("global_link", link, dir)
	say("global_note")
	return nil
}

// currentVersion 读取当前全局版本；broken 表示链接指向的版本已被删除
func currentVersion(lang string) (ver string, exists bool, broken bool) {
	link, err := currentLink(lang)
	if err != nil || !isLink(link) {
		return "", false, false
	}
	target, err := linkTarget(link)
	if err != nil {
		return "", true, true
	}
	ver = filepath.Base(target)
	if _, err := os.Stat(target); err != nil {
		return ver, true, true
	}
	return ver, true, false
}

// versionMark 生成 list 里版本行尾的来源标注（全局链接 / 项目声明）
func versionMark(ver, cur string, hasLink, broken bool, projectVer string) string {
	isGlobal := hasLink && ver == cur
	isLocal := projectVer != "" && projectVer == ver
	switch {
	case isGlobal && broken:
		return sayText("list_mark_broken")
	case isGlobal && isLocal:
		return sayText("list_mark_both")
	case isGlobal:
		return sayText("list_mark_global")
	case isLocal:
		return sayText("list_mark_local")
	}
	return ""
}

func cmdList(lang string) error {
	root, err := versionsRoot()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		say("list_none")
		say("list_hint", strings.Join(supportedLangs, " / "))
		return nil
	}
	langs := []string{}
	for _, e := range entries {
		if e.IsDir() {
			langs = append(langs, e.Name())
		}
	}
	sort.Strings(langs)
	if lang != "" {
		if lang, err = normalizeLang(lang); err != nil {
			return err
		}
		langs = []string{lang}
	}
	projVers, projFile := currentProjectVersions()
	any := false
	for _, l := range langs {
		lDir, err := langRoot(l)
		if err != nil {
			return err
		}
		verEntries, err := os.ReadDir(lDir)
		if err != nil {
			continue
		}
		vers := []string{}
		for _, e := range verEntries {
			if e.IsDir() && !strings.HasSuffix(e.Name(), stagingSuffix) {
				vers = append(vers, e.Name())
			}
		}
		if len(vers) == 0 {
			continue
		}
		sort.Slice(vers, func(i, j int) bool { return compareVersion(vers[i], vers[j]) < 0 })
		any = true
		cur, hasLink, broken := currentVersion(l)
		say("list_lang_header", l)
		for _, v := range vers {
			mark := versionMark(v, cur, hasLink, broken, projVers[l])
			say("list_version_item", v, mark)
		}
	}
	if any && projFile != "" {
		say("list_project_file", projFile)
	}
	if !any {
		if lang != "" {
			say("list_none_for_lang", lang)
		} else {
			say("list_none")
		}
	}
	// 统一检查失效的全局链接
	checkLangs := supportedLangs
	if lang != "" {
		checkLangs = []string{lang}
	}
	for _, l := range checkLangs {
		cur, hasLink, broken := currentVersion(l)
		if !hasLink || !broken {
			continue
		}
		say("list_broken_warn", l, cur)
		say("list_reinstall_hint", l, cur)
		say("list_switch_hint", l)
	}
	return nil
}

func cmdRemove(lang, ver string) error {
	lang, err := normalizeLang(lang)
	if err != nil {
		return err
	}
	if err := validateVersion(ver); err != nil {
		return err
	}
	if ver, err = resolveInstalledArg(lang, ver); err != nil {
		return err
	}
	dir, err := versionDir(lang, ver)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errf("remove_not_installed", lang, ver)
	}
	if err := ensureInsideNop(dir); err != nil {
		return err
	}
	if cur, hasLink, _ := currentVersion(lang); hasLink && cur == ver {
		say("remove_warn_global", lang, ver)
		if isInteractive() && !confirm(sayText("remove_confirm")) {
			say("remove_cancelled")
			return nil
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return errf("err_remove_fail", err)
	}
	say("remove_success", lang, ver)
	say("remove_note")
	if cur, hasLink, _ := currentVersion(lang); hasLink && cur == ver {
		say("remove_broken_warn", lang)
	}
	return nil
}

func cmdCacheClean(lang string, yes bool) error {
	root, err := versionsRoot()
	if err != nil {
		return err
	}
	if err := ensureInsideNop(root); err != nil {
		return err
	}
	if _, err := os.Stat(root); err != nil {
		say("cache_clean_no_dir")
		return nil
	}
	target := root
	desc := sayText("cache_scope_all")
	if lang != "" {
		if lang, err = normalizeLang(lang); err != nil {
			return err
		}
		if target, err = langRoot(lang); err != nil {
			return err
		}
		desc = sayText("cache_scope_lang", lang)
		if _, err := os.Stat(target); err != nil {
			say("cache_clean_no_lang", lang)
			return nil
		}
	}
	size := dirSize(target)
	say("cache_clean_warn", desc, target, humanSize(size))
	if !yes {
		if !isInteractive() {
			suffix := ""
			if lang != "" {
				suffix = " " + lang
			}
			return errf("cache_clean_noninteractive", suffix)
		}
		if !confirm(sayText("cache_clean_confirm")) {
			say("cache_clean_cancelled")
			return nil
		}
	}
	// 收集待删除条目
	entries, err := os.ReadDir(target)
	if err != nil {
		return err
	}

	toDelete := make([]string, 0, len(entries))
	for _, e := range entries {
		p := filepath.Join(target, e.Name())
		if err := ensureInsideNop(p); err != nil {
			return err
		}
		toDelete = append(toDelete, p)
	}

	if len(toDelete) == 0 {
		say("cache_clean_no_dir")
		return nil
	}

	// 逐个删除，失败不中断，最后汇总
	var failed []string
	for _, p := range toDelete {
		if err := os.RemoveAll(p); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", p, err))
		}
	}

	if len(failed) > 0 {
		for _, f := range failed {
			fmt.Fprint(os.Stderr, sayText("cache_clean_item_fail", f))
		}
		return errf("err_cache_clean_partial")
	}

	say("cache_clean_success", desc, humanSize(size))
	return nil
}

func cmdCacheList() error {
	root, err := versionsRoot()
	if err != nil {
		return err
	}
	if _, err := os.Stat(root); err != nil {
		say("cache_list_no_dir")
		return nil
	}
	type row struct {
		lang  string
		size  int64
		count int
	}
	rows := []row{}
	total := int64(0)
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		vers, _ := os.ReadDir(dir)
		count := 0
		for _, v := range vers {
			if v.IsDir() {
				count++
			}
		}
		size := dirSize(dir)
		rows = append(rows, row{lang: e.Name(), size: size, count: count})
		total += size
	}
	if len(rows) == 0 {
		say("cache_list_none")
		return nil
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].size > rows[j].size })
	say("cache_list_header", root)
	// 表头与数据行共用同一套列宽，中英文都不会错位
	say("cache_list_row",
		padRight(sayText("cache_list_columns"), 10),
		padLeft(sayText("cache_list_size"), 12),
		padLeft(sayText("cache_list_versions"), 10))
	say("cache_list_separator")
	for _, r := range rows {
		say("cache_list_row", padRight(r.lang, 10), padLeft(humanSize(r.size), 12), padLeft(sayText("cache_count", r.count), 10))
	}
	say("cache_list_separator")
	say("cache_list_total_row", padRight(sayText("cache_list_total"), 10), padLeft(humanSize(total), 12))
	return nil
}

// ============================================================
// 通用小工具
// ============================================================
func printVersion() {
	ver := buildVersion
	if ver == "" {
		ver = "dev"
	}
	osName, arch := hostOSArch()
	say("version_info", ver, osName, arch)
}

var helpLinesZh = []string{
	"nop —— 多语言运行时版本管理器（v0.4）",
	"",
	"核心特点：",
	"  · 单静态二进制，不依赖外部运行时",
	"  · 无 shim，不注入任何 shell 脚本，不修改 .bashrc / .zshrc / PowerShell 配置",
	"  · 依靠软链接切换全局版本（Windows 使用 mklink /D）",
	"  · 所有运行时统一存放在 ~/.nop/versions/<lang>/<version>",
	"",
	"用法：",
	"  nop <command> [args]",
	"",
	"【安装与全局版本】",
	"  install <lang> <version> [--dist <发行版>]",
	"        安装指定语言的指定版本",
	"        node / go / rust：拉取官方预编译包，解压部署",
	"        python：Unix 首次拉取源码做本机静态编译（耗时较长），已存在则直接复用缓存；",
	"                Windows 使用 CPython 官方独立发行包（免编译）",
	"        java：交互终端弹出 JDK 发行版选择（默认 Eclipse Temurin）；",
	"              非交互 CI 环境自动使用 Temurin，不会阻塞流水线；",
	"              --dist temurin|corretto|zulu|graalvm 可跳过交互直接指定",
	"        macOS 安装完成后自动清除 quarantine 隔离属性",
	"        所有语言安装完成后都会校验可执行文件能否正常运行",
	"        版本号支持模糊写法：install node 22 会解析到该主版本的最新补丁版",
	"",
	"  global <lang> <version>",
	"        设置机器全局默认版本，仅创建链接（软链接 / mklink /D），不修改 shell 配置",
	"",
	"  list [lang]",
	"        列出已安装版本，并标注 (global) / (local) 来源；不带 lang 时列出全部语言",
	"",
	"  remove / uninstall <lang> <version>",
	"        删除该语言的单个指定版本（uninstall 与 remove 等价），仅操作 versions 目录",
	"        版本号可用模糊写法：uninstall node 22 会删掉该主版本下最高的已装版本",
	"",
	"【项目级版本（v0.4）】",
	"  local [lang] [version] [--unset]",
	"        不带参数：查看当前项目 .nop.toml 的声明（向上逐级查找）",
	"        local node 22.0.0：把 node = \"22.0.0\" 写入 .nop.toml（保留文件里的注释与其他内容）",
	"        local node：查看 node 在本项目的声明",
	"        local node --unset：移除该语言的声明",
	"",
	"  exec [command] [args...]",
	"        按「.nop.toml > 全局版本」解析版本，仅为本次子进程注入 PATH",
	"        不带命令：拉起交互子 shell（Windows 为 %COMSPEC%，可用 NOP_SHELL 覆盖）",
	"        带命令：直接执行并透传退出码，输出不掺任何横幅（CI 友好）",
	"        示例：nop exec npm test    nop exec -- node --version",
	"        父 shell 完全不受影响，退出即还原",
	"",
	"【缓存维护】",
	"  cache clean [lang] [-y|--yes]",
	"        不带 lang：清空 versions 目录下全部语言的所有版本（执行前交互确认）",
	"        带 lang：清空该语言的全部已安装版本",
	"        -y / --yes：跳过确认，供 CI 自动化脚本使用",
	"",
	"  cache list",
	"        统计各语言占用的磁盘空间，并输出总占用",
	"",
	"  help",
	"        显示本帮助",
	"",
	"  --version, -v",
	"        显示版本号与编译目标平台",
	"",
	"  支持语言：" + strings.Join(supportedLangs, " / "),
	"  支持平台：Linux / macOS / Windows（amd64 · arm64）",
	"",
	"  注意：remove 只删除单个版本；cache clean 会一次性清空某语言的全部缓存版本。",
	"        全局链接指向的版本被删除后，list 会提示该版本不存在，请重新 install。",
	"        Windows 创建符号链接需要管理员权限或开启「开发者模式」。",
	"",
	"PATH 提示：nop 不会修改任何 shell 配置。",
	"  日常只需要一条命令的环境：nop exec <command>",
	"  需要长期在终端直接使用的运行时：请把 ~/.nop/current/<lang> 下的可执行目录自行加入 PATH。",
}

var helpLinesEn = []string{
	"nop — multi-language runtime version manager (v0.4)",
	"",
	"Highlights:",
	"  · Single static binary, no external runtime required",
	"  · No shims, no shell hooks, never touches .bashrc / .zshrc / PowerShell profiles",
	"  · Global versions switch through a symlink (mklink /D on Windows)",
	"  · Every runtime lives under ~/.nop/versions/<lang>/<version>",
	"",
	"Usage:",
	"  nop <command> [args]",
	"",
	"[Install & global version]",
	"  install <lang> <version> [--dist <flavor>]",
	"        Install a specific version of a language",
	"        node / go / rust: download the official prebuilt archive and unpack it",
	"        python: on Unix the first install builds from source (slow), later calls reuse the cache;",
	"                on Windows the official CPython standalone build is used (no compilation)",
	"        java: an interactive terminal gets a JDK distribution menu (default: Eclipse Temurin);",
	"              non-interactive CI silently uses Temurin and never blocks the pipeline;",
	"              --dist temurin|corretto|zulu|graalvm skips the menu",
	"        macOS: the quarantine attribute is cleared after installation",
	"        Every language is verified by launching the installed binary before reporting success",
	"        Fuzzy versions work too: install node 22 resolves to the latest 22.x patch release",
	"",
	"  global <lang> <version>",
	"        Set the machine-wide default, links only (symlink / mklink /D), no shell config touched",
	"",
	"  list [lang]",
	"        List installed versions, tagged (global) / (local); omit lang to list every language",
	"",
	"  remove / uninstall <lang> <version>",
	"        Remove one version of one language (uninstall is an alias); touches only versions/",
	"        Fuzzy versions work too: uninstall node 22 removes the highest installed 22.x",
	"",
	"[Per-project versions (v0.4)]",
	"  local [lang] [version] [--unset]",
	"        no args: show what the current project's .nop.toml declares (searched upward)",
	"        local node 22.0.0: write node = \"22.0.0\" into .nop.toml (comments and other keys preserved)",
	"        local node: show the node pin for this project",
	"        local node --unset: drop that language's pin",
	"",
	"  exec [command] [args...]",
	"        Resolve version by \".nop.toml > global\", inject PATH for this child process only",
	"        no command: start an interactive subshell (%COMSPEC% on Windows, override with NOP_SHELL)",
	"        with command: run it, pass the exit code through, print no banner (CI friendly)",
	"        e.g. nop exec npm test    nop exec -- node --version",
	"        The parent shell is untouched; everything is restored on exit",
	"",
	"[Cache maintenance]",
	"  cache clean [lang] [-y|--yes]",
	"        no lang: wipe every version of every language under versions/ (asks for confirmation)",
	"        with lang: wipe all installed versions of that language",
	"        -y / --yes: skip confirmation, for CI scripts",
	"",
	"  cache list",
	"        Report disk usage per language plus the total",
	"",
	"  help",
	"        Show this help",
	"",
	"  --version, -v",
	"        Show the version and the build target",
	"",
	"  Languages: " + strings.Join(supportedLangs, " / "),
	"  Platforms: Linux / macOS / Windows (amd64 · arm64)",
	"",
	"  Note: remove deletes a single version; cache clean wipes every version of a language at once.",
	"        If a globally linked version is removed, list reports it as broken — reinstall it.",
	"        Creating a link on Windows needs administrator rights or Developer Mode.",
	"",
	"PATH note: nop never edits your shell config.",
	"  One-off commands: nop exec <command>",
	"  Runtimes you want permanently: add the executable directory under ~/.nop/current/<lang> to PATH yourself.",
}

func helpText() []string {
	if lang == "zh" {
		return helpLinesZh
	}
	return helpLinesEn
}

func printHelp() {
	for _, line := range helpText() {
		fmt.Println(line)
	}
}
