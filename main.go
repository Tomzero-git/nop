// nop - Node Or Python version manager
//
// 硬性铁律（绝对不可打破）：
//   1. 禁止 shim 垫片
//   2. 禁止劫持/动态修改 PATH
//   3. 禁止注入 shell eval 钩子（不写 .bashrc/.zshrc 等）
//
// 核心设计：
//   - 解释器存放: ~/.nop/versions/{语言}/{版本}/
//   - 版本解析优先级:
//       1) 环境变量 NOP_SHELL_ENV  (当前终端会话临时生效)
//       2) 当前目录 .nop-version   (项目本地配置)
//       3) ~/.nop/global 软链接    (全局默认版本)
//   - 切换版本只改软链接或配置文件
//   - 执行命令：解析版本 -> 取解释器绝对路径 -> 直接 exec 原生二进制，无任何代理脚本
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	envKey      = "NOP_SHELL_ENV" // 会话级临时版本: "python=3.11 node=20"
	localFile   = ".nop-version"  // 本地配置: "python 3.11"
	nopDirName  = ".nop"
	versionsSub = "versions"
	globalLink  = "global"
)

// 支持的语言
var supportedLangs = []string{"python", "node"}

// ---------------------------------------------------------------------------
// 路径与工具函数
// ---------------------------------------------------------------------------

// nopHome 返回 ~/.nop
func nopHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法定位 home 目录: %w", err)
	}
	return filepath.Join(home, nopDirName), nil
}

// versionsRoot 返回 ~/.nop/versions
func versionsRoot() (string, error) {
	h, err := nopHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, versionsSub), nil
}

// versionDir 返回 ~/.nop/versions/{lang}/{version}
func versionDir(lang, version string) (string, error) {
	root, err := versionsRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, lang, version), nil
}

// globalLinkPath 返回 ~/.nop/global
func globalLinkPath() (string, error) {
	h, err := nopHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, globalLink), nil
}

// validateLang 校验语言合法性
func validateLang(lang string) error {
	for _, l := range supportedLangs {
		if l == lang {
			return nil
		}
	}
	return fmt.Errorf("不支持的语言: %s（仅支持 %s）", lang, strings.Join(supportedLangs, "|"))
}

// executableName 返回解释器在版本目录中的可执行文件名
func executableName(lang string) string {
	switch lang {
	case "python":
		return "python"
	case "node":
		return "node"
	}
	return ""
}

// pipName 返回 pip 可执行文件名
func pipName(lang string) string {
	switch lang {
	case "python":
		return "pip"
	case "node":
		// node 使用 npm，不走 pip
		return ""
	}
	return ""
}

// mustLangFromCmd 从命令名推断语言（支持带路径）
func langFromCmd(cmd string) (string, error) {
	base := filepath.Base(cmd)
	switch base {
	case "python", "python3", "py", "pip", "pip3":
		return "python", nil
	case "node", "nodejs", "npm":
		return "node", nil
	}
	return "", fmt.Errorf("暂不支持的命令: %s（仅支持 python/node/pip/npm）", base)
}

// ---------------------------------------------------------------------------
// 版本解析（优先级: env > local > global）
// ---------------------------------------------------------------------------

// Resolved 描述一次解析结果
type Resolved struct {
	Lang    string
	Version string
	Source  string // env | local | global
}

// resolve 按优先级解析指定语言的版本
func resolve(lang string) (*Resolved, error) {
	if r := fromEnv(lang); r != nil {
		return r, nil
	}
	if r := fromLocal(lang); r != nil {
		return r, nil
	}
	if r := fromGlobal(lang); r != nil {
		return r, nil
	}
	return nil, fmt.Errorf("无法为 %s 解析出任何版本，请先执行 `nop global %s <版本>` 或 `nop local %s <版本>`",
		lang, lang, lang)
}

// fromEnv 解析 NOP_SHELL_ENV，格式: "python=3.11 node=20"
func fromEnv(lang string) *Resolved {
	raw := os.Getenv(envKey)
	if raw == "" {
		return nil
	}
	for _, pair := range strings.Fields(raw) {
		k, v, ok := strings.Cut(pair, "=")
		if ok && k == lang && v != "" {
			return &Resolved{Lang: lang, Version: v, Source: "env"}
		}
	}
	return nil
}

// fromLocal 解析 ./.nop-version，格式: "python 3.11"（可多行，多语言）
func fromLocal(lang string) *Resolved {
	data, err := os.ReadFile(localFile)
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == lang {
			return &Resolved{Lang: lang, Version: fields[1], Source: "local"}
		}
	}
	return nil
}

// fromGlobal 从 ~/.nop/global 软链接反推 (lang, version)
func fromGlobal(wantLang string) *Resolved {
	link, err := globalLinkPath()
	if err != nil {
		return nil
	}
	target, err := os.Readlink(link)
	if err != nil {
		return nil
	}
	// target 形如 ~/.nop/versions/{lang}/{version}
	version := filepath.Base(target)
	lang := filepath.Base(filepath.Dir(target))
	if lang != wantLang {
		return nil
	}
	return &Resolved{Lang: lang, Version: version, Source: "global"}
}

// readGlobalTarget 直接读取软链接目标，返回 (lang, version)
func readGlobalTarget() (string, string, bool) {
	link, err := globalLinkPath()
	if err != nil {
		return "", "", false
	}
	target, err := os.Readlink(link)
	if err != nil {
		return "", "", false
	}
	return filepath.Base(filepath.Dir(target)), filepath.Base(target), true
}

// ---------------------------------------------------------------------------
// 子命令: list
// ---------------------------------------------------------------------------

func cmdList() error {
	root, err := versionsRoot()
	if err != nil {
		return err
	}
	glang, gver, hasGlobal := readGlobalTarget()

	for _, lang := range supportedLangs {
		// 收集已安装版本
		dir := filepath.Join(root, lang)
		installed := listInstalled(dir)

		// 当前生效版本
		activeStr := "(未设置)"
		if r, err := resolve(lang); err == nil {
			activeStr = fmt.Sprintf("%s (来自 %s)", r.Version, r.Source)
		}

		fmt.Printf("== %s ==\n", lang)
		fmt.Printf("  当前生效: %s\n", activeStr)
		if hasGlobal && glang == lang {
			fmt.Printf("  global  : %s\n", gver)
		}
		if len(installed) == 0 {
			fmt.Printf("  已安装  : (无)\n\n")
			continue
		}
		fmt.Printf("  已安装  :\n")
		for _, v := range installed {
			marker := "  "
			if r, err := resolve(lang); err == nil && r.Version == v {
				marker = "* "
			}
			fmt.Printf("    %s%s\n", marker, v)
		}
		fmt.Println()
	}
	return nil
}

// listInstalled 列出目录下的子目录名（即已安装版本），排序返回
func listInstalled(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// 子命令: global  —— 创建/覆盖 ~/.nop/global 软链接
// ---------------------------------------------------------------------------

func cmdGlobal(lang, version string) error {
	if err := validateLang(lang); err != nil {
		return err
	}
	if version == "" {
		return errors.New("缺少版本号")
	}

	target, err := versionDir(lang, version)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("版本未安装: %s %s（期望目录 %s 存在）", lang, version, target)
	}

	link, err := globalLinkPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return fmt.Errorf("创建 ~/.nop 失败: %w", err)
	}

	// 若已存在，先删除（拒绝覆盖真实目录）
	if _, err := os.Lstat(link); err == nil {
		// 是符号链接或文件 -> 删除；是真实目录 -> 拒绝
		if fi, err := os.Lstat(link); err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s 是真实目录，拒绝覆盖，请手动处理", link)
		}
		if err := os.Remove(link); err != nil {
			return fmt.Errorf("移除旧软链接失败: %w", err)
		}
	}

	if err := os.Symlink(target, link); err != nil {
		return fmt.Errorf("创建软链接失败: %w", err)
	}
	fmt.Printf("已设置 global -> %s %s\n", lang, version)
	return nil
}

// ---------------------------------------------------------------------------
// 子命令: local  —— 写入 ./.nop-version
// ---------------------------------------------------------------------------

func cmdLocal(lang, version string) error {
	if err := validateLang(lang); err != nil {
		return err
	}
	if version == "" {
		return errors.New("缺少版本号")
	}

	target, err := versionDir(lang, version)
	if err != nil {
		return err
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return fmt.Errorf("版本未安装: %s %s（期望目录 %s 存在）", lang, version, target)
	}

	// 读取现有条目，保留其它语言，替换当前语言
	var lines []string
	if data, err := os.ReadFile(localFile); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 1 && fields[0] == lang {
				continue // 丢弃旧条目
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, fmt.Sprintf("%s %s", lang, version))
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(localFile, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", localFile, err)
	}
	fmt.Printf("已写入 %s: %s %s\n", localFile, lang, version)
	return nil
}

// ---------------------------------------------------------------------------
// 子命令: shell  —— 打印 export 语句（用户显式 eval）
// ---------------------------------------------------------------------------

func cmdShell(lang, version string) error {
	if err := validateLang(lang); err != nil {
		return err
	}
	if version == "" {
		return errors.New("缺少版本号")
	}

	target, err := versionDir(lang, version)
	if err != nil {
		return err
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return fmt.Errorf("版本未安装: %s %s（期望目录 %s 存在）", lang, version, target)
	}

	// 读取现有 NOP_SHELL_ENV，替换当前语言条目
	var pairs []string
	if raw := os.Getenv(envKey); raw != "" {
		for _, p := range strings.Fields(raw) {
			k, _, ok := strings.Cut(p, "=")
			if ok && k != lang {
				pairs = append(pairs, p)
			}
		}
	}
	pairs = append(pairs, fmt.Sprintf("%s=%s", lang, version))
	joined := strings.Join(pairs, " ")

	// 仅打印 export，不做任何自动注入
	// 使用方式: eval "$(nop shell python 3.11)"
	fmt.Printf("export %s='%s'\n", envKey, joined)
	return nil
}

// ---------------------------------------------------------------------------
// 子命令: run  —— 解析版本 -> 绝对路径直接 exec 原生二进制
// ---------------------------------------------------------------------------

func cmdRun(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: nop run [命令] [参数...]")
	}

	lang, err := langFromCmd(args[0])
	if err != nil {
		return err
	}

	r, err := resolve(lang)
	if err != nil {
		return err
	}

	exe := filepath.Join(mustVersionDir(r.Lang, r.Version), executableName(r.Lang))
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("解释器可执行文件不存在: %s", exe)
	}

	// 关键：不做任何中间脚本，绝对路径直接执行
	return execBinary(exe, args[1:])
}

// execBinary 用绝对路径 exec 原生二进制，零代理
func execBinary(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		return fmt.Errorf("执行 %s 失败: %w", exe, err)
	}
	return nil
}

// mustVersionDir 忽略错误版本目录（resolve 成功后路径必然可构造）
func mustVersionDir(lang, version string) string {
	d, err := versionDir(lang, version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nop: 无法构造版本目录: %v\n", err)
		os.Exit(1)
	}
	return d
}

// ---------------------------------------------------------------------------
// 子命令: pip  —— 调用当前 python 版本目录下的 pip
// ---------------------------------------------------------------------------

func cmdPip(args []string) error {
	r, err := resolve("python")
	if err != nil {
		return err
	}

	// pip 通常位于 {version}/bin/pip (unix) 或 {version}/Scripts/pip.exe (win)
	base := mustVersionDir(r.Lang, r.Version)
	candidates := []string{
		filepath.Join(base, "bin", "pip"),
		filepath.Join(base, "bin", "pip3"),
		filepath.Join(base, "Scripts", "pip.exe"),
		filepath.Join(base, "pip"),
	}

	var exe string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			exe = c
			break
		}
	}
	if exe == "" {
		// 退而求其次：用 python -m pip 执行
		pyExe := filepath.Join(base, executableName("python"))
		if _, err := os.Stat(pyExe); err != nil {
			return fmt.Errorf("未找到 pip，且 python 可执行文件不存在: %s", pyExe)
		}
		return execBinary(pyExe, append([]string{"-m", "pip"}, args...))
	}

	return execBinary(exe, args)
}

// ---------------------------------------------------------------------------
// 子命令: npm  —— 调用当前 node 版本目录下的 npm
// ---------------------------------------------------------------------------

func cmdNpm(args []string) error {
	r, err := resolve("node")
	if err != nil {
		return err
	}

	base := mustVersionDir(r.Lang, r.Version)
	candidates := []string{
		filepath.Join(base, "bin", "npm"),
		filepath.Join(base, "bin", "npm.cmd"),
		filepath.Join(base, "Scripts", "npm.cmd"),
		filepath.Join(base, "npm"),
	}

	var exe string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			exe = c
			break
		}
	}
	if exe == "" {
		return fmt.Errorf("未找到 npm，请确认 node %s 已包含 npm（检查目录 %s）", r.Version, base)
	}

	return execBinary(exe, args)
}

// ---------------------------------------------------------------------------
// 入口 & 帮助
// ---------------------------------------------------------------------------

const usage = `nop - Node Or Python version manager

用法:
  nop list                                      列出已安装版本与当前生效版本
  nop global <python|node> <版本>               设置全局默认版本（软链接 ~/.nop/global）
  nop local  <python|node> <版本>               写入当前目录 .nop-version
  nop shell  <python|node> <版本>               打印 export 语句（仅当前终端会话）
  nop run    <命令> [参数...]                   用当前版本解释器执行命令
  nop pip    [pip参数...]                       用当前 python 版本的 pip
  nop npm    [npm参数...]                       用当前 node 版本的 npm

说明:
  - 版本存放路径: ~/.nop/versions/{语言}/{版本}/
  - 版本解析优先级: NOP_SHELL_ENV > ./.nop-version > ~/.nop/global
  - 本工具不生成 shim、不修改 PATH、不注入 shell 钩子
`

func printUsage() {
	fmt.Fprint(os.Stderr, usage)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage()
		os.Exit(1)
	}

	sub := args[0]
	rest := args[1:]

	var err error
	switch sub {
	case "list":
		if len(rest) != 0 {
			err = errors.New("用法: nop list")
			break
		}
		err = cmdList()

	case "global":
		if len(rest) != 2 {
			err = errors.New("用法: nop global <python|node> <版本>")
			break
		}
		err = cmdGlobal(rest[0], rest[1])

	case "local":
		if len(rest) != 2 {
			err = errors.New("用法: nop local <python|node> <版本>")
			break
		}
		err = cmdLocal(rest[0], rest[1])

	case "shell":
		if len(rest) != 2 {
			err = errors.New("用法: nop shell <python|node> <版本>")
			break
		}
		err = cmdShell(rest[0], rest[1])

	case "run":
		err = cmdRun(rest)

	case "pip":
		err = cmdPip(rest)

	case "npm":
		err = cmdNpm(rest)

	case "-h", "--help", "help":
		printUsage()
		return

	default:
		err = fmt.Errorf("未知子命令: %s\n\n%s", sub, usage)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "nop: %v\n", err)
		os.Exit(1)
	}
}