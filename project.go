package main

/*
project.go —— 项目级版本声明（.nop.toml）
职责：
  1. .nop.toml 的读取（向上查找项目根）与原地改写
  2. `nop local` 的三种形态：查看 / 写入 / 清除
  3. 供 `nop exec`、`nop list` 复用的版本优先级解析

文件格式（TOML 子集，一行一个语言，只认顶层 key）：
    # .nop.toml —— nop 项目级运行时版本声明
    node = "22.0.0"
    python = "3.12.0"

不引入 TOML 依赖：nop 只关心「语言 → 版本号」这一层，
其余内容（[table]、别的 key、注释）原样保留，不清洗用户手写的文件。
*/
import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const projectFileName = ".nop.toml"

// projectHeader 新建 .nop.toml 时写入的说明头
var projectHeaderLines = []string{
	"# .nop.toml —— nop 项目级运行时版本声明",
	"# 写入：nop local <lang> <version>",
	"# 清除：nop local <lang> --unset",
	"# 生效：nop exec（在该项目下开子 shell 或直接跑命令）",
	"# 优先级：命令行 > .nop.toml > 全局版本（nop global）",
	"",
}

// ============================================================
// 定位与解析
// ============================================================

// findProjectFile 从 start 逐级向上查找 .nop.toml，返回最近的一个。
// 与 .gitignore / .nvmrc 的习惯一致：子目录里跑命令，仍能找到项目根的声明。
func findProjectFile(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		p := filepath.Join(dir, projectFileName)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// parseTomlLine 解析单行 key = "value"。
// 注释行、空行、[table] 头、无等号的行一律返回 false，由调用方原样保留。
func parseTomlLine(raw string) (key, value string, ok bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
		return "", "", false
	}
	i := strings.Index(line, "=")
	if i <= 0 {
		return "", "", false
	}
	key = strings.Trim(strings.TrimSpace(line[:i]), `"'`)
	value = strings.TrimSpace(line[i+1:])
	// 去掉行尾注释（版本号里不会出现 #，安全）
	if j := strings.Index(value, "#"); j >= 0 {
		value = strings.TrimSpace(value[:j])
	}
	value = strings.Trim(value, `"'`)
	if key == "" || value == "" {
		return "", "", false
	}
	return key, value, true
}

func isSupportedLang(s string) bool {
	for _, l := range supportedLangs {
		if l == s {
			return true
		}
	}
	return false
}

// firstTableLine 返回第一个 [table] 表头所在行号；没有表头则返回总行数。
// nop 只认顶层 key，表内内容既不被解析、也不会被写入位置污染。
func firstTableLine(lines []string) int {
	for i, raw := range lines {
		if strings.HasPrefix(strings.TrimSpace(raw), "[") {
			return i
		}
	}
	return len(lines)
}

// readProjectVersions 读取 .nop.toml 顶层里被 nop 认得的语言版本。
// 版本号一律过白名单校验：.nop.toml 可能是别人写的，不能让它带着 ../ 走进 versions 之外的路径。
func readProjectVersions(path string) map[string]string {
	vers := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return vers
	}
	lines := strings.Split(string(data), "\n")
	limit := firstTableLine(lines)
	for i := 0; i < limit; i++ {
		k, v, ok := parseTomlLine(lines[i])
		if !ok {
			continue
		}
		k = strings.ToLower(k)
		if !isSupportedLang(k) || validateVersion(v) != nil {
			continue
		}
		vers[k] = v
	}
	return vers
}

// sortedProjectLangs 让输出顺序稳定：先按 supportedLangs 顺序，再按字典序兜底
func sortedProjectLangs(vers map[string]string) []string {
	langs := make([]string, 0, len(vers))
	for l := range vers {
		langs = append(langs, l)
	}
	rank := func(l string) int {
		for i, s := range supportedLangs {
			if s == l {
				return i
			}
		}
		return len(supportedLangs)
	}
	sort.Slice(langs, func(i, j int) bool {
		if ri, rj := rank(langs[i]), rank(langs[j]); ri != rj {
			return ri < rj
		}
		return langs[i] < langs[j]
	})
	return langs
}

// ============================================================
// 原地改写
// ============================================================

// writeProjectVersion 写入或更新单个语言版本：命中顶层已有行就替换，否则插入顶层末尾，
// 其余行（注释、其他 key、[table] 段落）一个字节都不动。
func writeProjectVersion(path, lang, ver string) error {
	entry := fmt.Sprintf("%s = %q", lang, ver)

	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	} else {
		lines = append(lines, projectHeaderLines...)
	}

	// 只在顶层区间内替换，避免把 [table] 里的同名 key 改成语义错误的顶层行
	limit := firstTableLine(lines)
	replaced := false
	for i := 0; i < limit; i++ {
		if k, _, ok := parseTomlLine(lines[i]); ok && strings.EqualFold(k, lang) {
			lines[i] = entry
			replaced = true
		}
	}
	if !replaced {
		insertAt := limit
		// 顶层末尾若是空行，插在空行之前，视觉上更贴近其他版本行
		if insertAt > 0 && strings.TrimSpace(lines[insertAt-1]) == "" {
			insertAt--
		}
		block := []string{entry}
		// 紧接着就是 [table] 时补一个空行，保持 TOML 的呼吸感
		if insertAt < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[insertAt]), "[") {
			block = append(block, "")
		}
		lines = append(lines[:insertAt], append(block, lines[insertAt:]...)...)
	}
	return writeFileAtomic(path, strings.Join(lines, "\n")+"\n")
}

// removeProjectVersion 删除某语言的顶层声明，返回是否真的删掉了
func removeProjectVersion(path, lang string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	limit := firstTableLine(lines)
	kept := make([]string, 0, len(lines))
	removed := false
	skipBlank := false
	for i, raw := range lines {
		if i < limit {
			if k, _, ok := parseTomlLine(raw); ok && strings.EqualFold(k, lang) {
				removed = true
				skipBlank = true
				continue
			}
		}
		// 删掉条目后，顺带吃掉为它留出的那个空行，避免文件顶部残留空白
		if skipBlank && strings.TrimSpace(raw) == "" {
			skipBlank = false
			continue
		}
		skipBlank = false
		kept = append(kept, raw)
	}
	if !removed {
		return false, nil
	}
	for len(kept) > 0 && strings.TrimSpace(kept[0]) == "" {
		kept = kept[1:]
	}
	return true, writeFileAtomic(path, strings.Join(kept, "\n")+"\n")
}

// writeFileAtomic 先写同目录临时文件再 rename，避免写一半留下残缺的 .nop.toml
func writeFileAtomic(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, projectFileName+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// ============================================================
// 版本优先级解析
// ============================================================

// resolveVersion 按「.nop.toml > 全局版本」解析某语言在项目里应使用的版本。
// source 取值 local / global，供输出时标注来源。
func resolveVersion(projVers map[string]string, lang string) (ver, source string, ok bool) {
	if v, hit := projVers[lang]; hit {
		return v, "local", true
	}
	if v, hasLink, broken := currentVersion(lang); hasLink && !broken {
		return v, "global", true
	}
	return "", "", false
}

// isVersionInstalled 判断某语言版本是否已落地到 versions 目录
func isVersionInstalled(lang, ver string) bool {
	dir, err := versionDir(lang, ver)
	if err != nil {
		return false
	}
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// currentProjectVersions 读取当前工作目录所属项目的声明；找不到返回空表。
// file 为空表示当前不在任何项目里，供 list 标注与提示使用。
func currentProjectVersions() (vers map[string]string, file string) {
	vers = map[string]string{}
	cwd, err := os.Getwd()
	if err != nil {
		return vers, ""
	}
	f, ok := findProjectFile(cwd)
	if !ok {
		return vers, ""
	}
	return readProjectVersions(f), f
}

// ============================================================
// nop local
// ============================================================

func cmdLocal(lang, ver string, unset bool) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	file, found := findProjectFile(cwd)

	// 形态一：nop local —— 查看当前项目声明
	if lang == "" {
		if !found {
			say("local_no_file", projectFileName)
			say("local_no_file_hint", projectFileName)
			return nil
		}
		vers := readProjectVersions(file)
		say("local_file_header", file)
		if len(vers) == 0 {
			say("local_empty")
			return nil
		}
		for _, l := range sortedProjectLangs(vers) {
			mark := ""
			if !isVersionInstalled(l, vers[l]) {
				mark = sayText("local_mark_missing")
			}
			row := fmt.Sprintf("  %s%s %s", padRight(l, 8), padRight(vers[l], 12), mark)
			fmt.Println(strings.TrimRight(row, " "))
		}
		return nil
	}

	lang, err = normalizeLang(lang)
	if err != nil {
		return err
	}

	// 形态二：nop local <lang> --unset
	if unset {
		if !found {
			say("local_unset_none", lang)
			return nil
		}
		removed, err := removeProjectVersion(file, lang)
		if err != nil {
			return errf("err_write_project", file, err)
		}
		if !removed {
			say("local_unset_none", lang)
			return nil
		}
		say("local_unset_ok", lang, file)
		return nil
	}

	// 形态三：nop local <lang> —— 查询单个语言
	if ver == "" {
		if !found {
			say("local_query_absent", lang)
			return nil
		}
		v, hit := readProjectVersions(file)[lang]
		if !hit {
			say("local_query_absent", lang)
			return nil
		}
		say("local_query_ok", lang, v, file)
		if !isVersionInstalled(lang, v) {
			say("local_install_hint", lang, v)
		}
		return nil
	}

	// 形态四：nop local <lang> <version> —— 写入
	if err := validateVersion(ver); err != nil {
		return err
	}
	// 模糊版本号落盘前先解析成具体版本，.nop.toml 里只存可复现的完整版本号
	if isFuzzy(ver) {
		exact, err := resolveRemote(lang, ver)
		if err != nil {
			return err
		}
		if exact != normalizeSpec(ver) {
			say("fuzzy_resolved", ver, exact)
		}
		ver = exact
	}
	if !found {
		file = filepath.Join(cwd, projectFileName)
	}
	if err := writeProjectVersion(file, lang, ver); err != nil {
		return errf("err_write_project", file, err)
	}
	say("local_set_ok", lang, ver, file)
	if !isVersionInstalled(lang, ver) {
		say("local_install_hint", lang, ver)
	}
	say("local_exec_hint")
	return nil
}
