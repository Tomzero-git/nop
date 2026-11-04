package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ============================================================
// 版本规格解析
//
// 两种写法：
//   精确  22.11.0   —— 原样使用
//   模糊  22 / 22.11 —— 前缀匹配，取满足条件的最高版本
//
// 模糊匹配的数据来源按场景区分：
//   install             查该语言官方索引取最新补丁号（java 交给 adoptium 自己解析）
//   global / uninstall  只扫 versions 目录，不联网，结果可预期、离线可用
//
// 模糊版本号只用于命令行输入。.nop.toml 与 nop exec 一律要求完整版本号，
// 否则同一份配置在不同机器上会装出不同版本，项目就不可复现了。
// ============================================================

// normalizeSpec 去掉常见前缀（v / go）与首尾空白
func normalizeSpec(spec string) string {
	s := strings.TrimSpace(spec)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "go")
	return s
}

// specParts 把版本拆成数字段；含预发布后缀（如 27.0.0-alpha、3.14.0a1）时返回 nil
func specParts(version string) []int {
	s := normalizeSpec(version)
	if s == "" {
		return nil
	}
	segs := strings.Split(s, ".")
	parts := make([]int, 0, len(segs))
	for _, seg := range segs {
		if seg == "" || len(seg) > 9 {
			return nil
		}
		n, err := strconv.Atoi(seg)
		if err != nil || n < 0 {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}

// isFuzzy 判断是否为模糊规格（缺完整补丁号，如 22 或 22.11）
func isFuzzy(spec string) bool {
	parts := specParts(spec)
	return parts != nil && len(parts) < 3
}

// versionMatches 判断版本 version 是否落在规格 spec 的前缀范围内
func versionMatches(version string, spec []int) bool {
	parts := specParts(version)
	if parts == nil || len(parts) < len(spec) {
		return false
	}
	for i := range spec {
		if parts[i] != spec[i] {
			return false
		}
	}
	return true
}

// sortVersionsDesc 版本号从高到低排序
func sortVersionsDesc(list []string) {
	sort.Slice(list, func(i, j int) bool { return compareVersion(list[i], list[j]) > 0 })
}

// specText 把数字段还原成用于展示的字符串
func specText(parts []int) string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strconv.Itoa(p)
	}
	return strings.Join(out, ".")
}

// ============================================================
// 已安装版本匹配
// ============================================================

// installedVersions 列出某语言已安装的版本目录名
func installedVersions(lang string) []string {
	root, err := versionsRoot()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(root, lang))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// matchInstalled 在已安装版本里找所有命中规格的版本（降序）
// 精确规格不做扫描，直接原样返回，交给调用方校验目录是否存在
func matchInstalled(lang, spec string) []string {
	if !isFuzzy(spec) {
		return []string{normalizeSpec(spec)}
	}
	parts := specParts(spec)
	var hits []string
	for _, v := range installedVersions(lang) {
		if versionMatches(v, parts) {
			hits = append(hits, v)
		}
	}
	sortVersionsDesc(hits)
	return hits
}

// resolveInstalledArg 把命令行里的版本规格解析成"已安装的具体版本"
// 只用于 global / uninstall 这类针对本地已有版本的命令，不联网
func resolveInstalledArg(lang, spec string) (string, error) {
	if !isFuzzy(spec) {
		return spec, nil
	}
	hits := matchInstalled(lang, spec)
	if len(hits) == 0 {
		installed := installedVersions(lang)
		sortVersionsDesc(installed)
		if len(installed) == 0 {
			installed = []string{sayText("fuzzy_none")}
		}
		return "", errf("err_fuzzy_no_installed", lang, spec, strings.Join(installed, ", "))
	}
	if len(hits) > 1 {
		say("fuzzy_multi_match", strings.Join(hits, ", "), hits[0])
	}
	say("fuzzy_pick", spec, hits[0])
	return hits[0], nil
}

// ============================================================
// 远端索引解析
// ============================================================

// remoteTimeout 索引查询超时：索引本身是几 KB 到几百 KB 的文本
const remoteTimeout = 20 * time.Second

// remoteJSONVersions 从形如 [{"version":"v22.11.0"}] 的索引里挑最高匹配。
// 传多个 URL 时按顺序回退，全部失败才报最后一个错误（go.dev 在部分地区不可达）。
func remoteJSONVersions(indexURLs []string, prefix string, spec []int) (string, error) {
	var (
		body     string
		lastURL  string
		lastErrs error
	)
	for _, u := range indexURLs {
		b, err := fetchTextTimeout(u, remoteTimeout)
		if err != nil {
			lastURL, lastErrs = u, err
			continue
		}
		body, lastURL, lastErrs = b, u, nil
		break
	}
	if lastErrs != nil {
		return "", errf("err_fuzzy_query", lastURL, lastErrs)
	}
	indexURL := lastURL
	var items []struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		return "", errf("err_fuzzy_parse", indexURL, err)
	}
	best := ""
	for _, it := range items {
		v := strings.TrimPrefix(it.Version, prefix)
		if !versionMatches(v, spec) {
			continue
		}
		if best == "" || compareVersion(v, best) > 0 {
			best = v
		}
	}
	if best == "" {
		return "", errf("err_fuzzy_no_match", specText(spec), indexURL)
	}
	return best, nil
}

// remotePython 解析 python.org 的版本目录列表
func remotePython(spec []int) (string, error) {
	const indexURL = "https://www.python.org/ftp/python/"
	body, err := fetchTextTimeout(indexURL, remoteTimeout)
	if err != nil {
		return "", errf("err_fuzzy_query", indexURL, err)
	}
	re := regexp.MustCompile(`href="(\d+\.\d+\.\d+)/"`)
	best := ""
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		v := m[1]
		if !versionMatches(v, spec) {
			continue
		}
		if best == "" || compareVersion(v, best) > 0 {
			best = v
		}
	}
	if best == "" {
		return "", errf("err_fuzzy_no_match", specText(spec), indexURL)
	}
	return best, nil
}

// remoteRust 探测 rust 的版本：官方发行号固定为 X.Y.0
func remoteRust(spec []int) (string, error) {
	if len(spec) != 2 {
		return "", errf("err_fuzzy_unsupported", "rust")
	}
	cand := fmt.Sprintf("%d.%d.0", spec[0], spec[1])
	url := fmt.Sprintf("https://static.rust-lang.org/dist/channel-rust-%s.toml", cand)
	ok, err := remoteExists(url)
	if err != nil {
		return "", errf("err_fuzzy_query", url, err)
	}
	if !ok {
		return "", errf("err_fuzzy_no_match", specText(spec), "https://static.rust-lang.org/dist/")
	}
	return cand, nil
}

// remoteExists 用 HEAD 探测远端文件是否存在
func remoteExists(url string) (bool, error) {
	client := &http.Client{Timeout: remoteTimeout}
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK, nil
}

// resolveRemote 把模糊规格解析成远端最新的具体版本
func resolveRemote(lang, spec string) (string, error) {
	if !isFuzzy(spec) {
		return normalizeSpec(spec), nil
	}
	parts := specParts(spec)
	switch lang {
	case "node":
		return remoteJSONVersions([]string{
			"https://nodejs.org/dist/index.json",
			"https://npmmirror.com/mirrors/node/index.json",
		}, "v", parts)
	case "go":
		// go 的默认索引只含最近两个大版本，老版本必须带 include=all；
		// go.dev 在部分地区不可达，回退到官方镜像 golang.google.cn
		return remoteJSONVersions([]string{
			"https://go.dev/dl/?mode=json&include=all",
			"https://golang.google.cn/dl/?mode=json&include=all",
		}, "go", parts)
	case "python":
		return remotePython(parts)
	case "rust":
		return remoteRust(parts)
	case "java":
		// adoptium 的 latest 接口本身就接受主版本号，交给它解析
		return specText(parts), nil
	}
	return "", errf("err_fuzzy_unsupported", lang)
}
