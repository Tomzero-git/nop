package main

/*
lang.go —— 语言专属逻辑层
职责：node / go / rust / java / python 的版本匹配、架构与下载地址，
以及各语言自己的安装流程（预编译包解压、Rust 独立包/静默安装、Python 源码编译）。
平台差异（架构命名、软链接/Junction、macOS 隔离属性、编译环境）一律走 platform.go。
*/
import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// supportedLangs 是 v0.3 支持管理的运行时
var supportedLangs = []string{"node", "python", "go", "java", "rust"}

// javaDistro 描述一个可选的 JDK 发行版
type javaDistro struct {
	id   string
	name string
	note string
}

var javaDistros = []javaDistro{
	{id: "temurin", name: "Eclipse Temurin (HotSpot)", note: "默认发行版，社区使用最广"},
	{id: "corretto", name: "Amazon Corretto", note: "AWS 维护，长期支持"},
	{id: "zulu", name: "Azul Zulu", note: "Azul 社区版，平台覆盖全"},
	{id: "graalvm", name: "Oracle GraalVM", note: "支持原生镜像与多语言"},
}

const defaultJavaDistro = "temurin"

// ============================================================
// artifact 描述一个待安装的上游制品。
// checksumURL / checksumRaw 是校验扩展点：v0.3 已接入 sha256 校验，
// 后续版本可以在这里扩展为统一的哈希清单或签名校验。
type artifact struct {
	url              string
	fileName         string // 落盘用的文件名（URL 末段不规范时手工指定）
	kind             string // targz / zip / rust-standalone / rust-msi
	strip            int
	checksumURL      string
	checksumKey      string // 在校验文本里匹配的文件名
	checksumRaw      string // 直接的 sha256（上游 API 已给出时）
	extra            string // kind 专属参数（如 rust 的 target triple）
	checksumOptional bool   // 上游不再随版本发布校验文件时不阻断安装，只提示跳过。
	// python.org 自 3.12 起已移除版本目录下的 SHA256SUMS，只能用这个兜底。
}

func buildArtifact(lang, ver, dist string) (artifact, error) {
	p, err := hostPlatform()
	if err != nil {
		return artifact{}, err
	}
	switch lang {
	case "node":
		return nodeArtifact(p, ver)
	case "go":
		return goArtifact(p, ver)
	case "java":
		return javaArtifact(p, ver, dist)
	case "rust":
		return rustArtifact(p, ver)
	}
	return artifact{}, errf("err_artifact_flow", lang)
}

func nodeArtifact(p platform, ver string) (artifact, error) {
	name := fmt.Sprintf("node-v%s-%s-%s.%s", ver, p.nodeOS, p.nodeArch, p.archiveExt)
	return artifact{
		url:         fmt.Sprintf("https://nodejs.org/dist/v%s/%s", ver, name),
		fileName:    name,
		kind:        p.archiveKind(),
		strip:       1,
		checksumURL: fmt.Sprintf("https://nodejs.org/dist/v%s/SHASUMS256.txt", ver),
		checksumKey: name,
	}, nil
}

func goArtifact(p platform, ver string) (artifact, error) {
	if !strings.Contains(ver, ".") {
		return artifact{}, errf("err_go_full_version", ver)
	}
	name := fmt.Sprintf("go%s.%s-%s.%s", ver, p.goOS, p.goArch, p.archiveExt)
	return artifact{
		url:         "https://dl.google.com/go/" + name,
		fileName:    name,
		kind:        p.archiveKind(),
		strip:       1,
		checksumURL: "https://dl.google.com/go/" + name + ".sha256",
		checksumKey: name,
	}, nil
}

func rustArtifact(p platform, ver string) (artifact, error) {
	art := artifact{extra: p.rustTriple}
	if p.os == "windows" {
		// Windows 没有解压即用的独立包，使用官方 MSI 静默安装
		art.kind = "rust-msi"
		art.fileName = fmt.Sprintf("rust-%s-%s.msi", ver, p.rustTriple)
	} else {
		art.kind = "rust-standalone"
		art.fileName = fmt.Sprintf("rust-%s-%s.tar.gz", ver, p.rustTriple)
	}
	art.url = "https://static.rust-lang.org/dist/" + art.fileName
	art.checksumURL = art.url + ".sha256"
	art.checksumKey = art.fileName
	return art, nil
}

// javaMajor 从 21 / 21.0.5 / 17.0.9+11 中取出主版本号
func javaMajor(ver string) string {
	i := 0
	for i < len(ver) && ver[i] >= '0' && ver[i] <= '9' {
		i++
	}
	if i == 0 {
		return ver
	}
	return ver[:i]
}

func javaArtifact(p platform, ver, dist string) (artifact, error) {
	major := javaMajor(ver)
	ext := p.archiveExt
	art := artifact{kind: p.archiveKind(), strip: 1}

	switch dist {
	case "temurin":
		if ver == major {
			// 只给了主版本：取该大版本最新的 GA
			art.url = fmt.Sprintf("https://api.adoptium.net/v3/binary/latest/%s/ga/%s/%s/jdk/hotspot/normal/eclipse",
				major, p.adoptiumOS, p.adoptiumArch)
		} else {
			art.url = fmt.Sprintf("https://api.adoptium.net/v3/binary/version/jdk-%s/%s/%s/jdk/hotspot/normal/eclipse",
				ver, p.adoptiumOS, p.adoptiumArch)
		}
		art.fileName = fmt.Sprintf("temurin-jdk%s-%s-%s.%s", major, p.adoptiumOS, p.adoptiumArch, ext)
	case "corretto":
		art.url = fmt.Sprintf("https://corretto.aws/downloads/latest/amazon-corretto-%s-%s-%s-jdk.%s",
			major, p.correttoArch, p.correttoOS, ext)
		art.fileName = fmt.Sprintf("amazon-corretto-%s-%s-%s-jdk.%s", major, p.correttoArch, p.correttoOS, ext)
	case "zulu":
		url, sum, err := fetchZuluBundle(p, major, ext)
		if err != nil {
			return artifact{}, err
		}
		art.url = url
		art.checksumRaw = sum
		art.fileName = url[strings.LastIndex(url, "/")+1:]
	case "graalvm":
		// Oracle GraalVM 官方命名：graalvm-jdk-<ver>_<os>-<arch>_bin.<ext>
		// 例如：graalvm-jdk-21_linux-x64_bin.tar.gz
		graalOS := p.graalOS
		graalArch := p.graalArch
		art.url = fmt.Sprintf("https://download.oracle.com/graalvm/%s/archive/graalvm-jdk-%s_%s-%s_bin.%s",
			major, ver, graalOS, graalArch, ext)
		art.fileName = fmt.Sprintf("graalvm-jdk-%s_%s-%s_bin.%s", ver, graalOS, graalArch, ext)
	default:
		return artifact{}, errf("err_unsupported_dist", dist, "temurin / corretto / zulu / graalvm")
	}
	return art, nil
}

// fetchZuluBundle 通过 Azul 官方 API 解析当前平台最新 JDK 的下载地址与哈希
func fetchZuluBundle(p platform, major, ext string) (string, string, error) {
	api := fmt.Sprintf("https://api.azul.com/zulu/download/community/v1.0/bundles/latest/"+
		"?bundle_type=jdk&jdk_version=%s&os=%s&arch=%s&hw_bitness=64&ext=%s",
		major, p.azulOS, p.azulArch, ext)

	type zuluBundle struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256_hash"`
	}

	body, err := fetchText(api)
	if err != nil {
		return "", "", errf("err_zulu_query", err)
	}

	var bundle zuluBundle
	// 先尝试解析为单对象
	if err := json.Unmarshal([]byte(body), &bundle); err == nil && bundle.URL != "" {
		return bundle.URL, bundle.SHA256, nil
	}

	// 单对象失败或 URL 为空，尝试数组
	var arr []zuluBundle
	if err2 := json.Unmarshal([]byte(body), &arr); err2 != nil || len(arr) == 0 {
		return "", "", errf("err_zulu_parse", err)
	}
	bundle = arr[0]

	if bundle.URL == "" {
		return "", "", errf("err_zulu_no_bundle", major)
	}
	return bundle.URL, bundle.SHA256, nil
}

func cmdInstall(lang, ver, dist string) error {
	lang, err := normalizeLang(lang)
	if err != nil {
		return err
	}
	if err := validateVersion(ver); err != nil {
		return err
	}
	// 模糊版本号（22 / 1.23 / 3.12）先向官方索引解析出具体补丁号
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
	if dist != "" && lang != "java" {
		return errf("install_dist_only_java", lang)
	}

	dir, err := versionDir(lang, ver)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		say("install_exists", lang, ver, dir)
		say("install_reinstall_hint", lang, ver)
		return nil
	}

	if lang == "java" {
		// 交互终端弹菜单；--dist 已指定则跳过；CI 非交互直接用默认发行版，不阻塞流水线
		if dist, err = selectJavaDistro(dist); err != nil {
			return err
		}
		say("install_dist_label", dist)
	}

	if lang == "python" {
		return installPythonByPlatform(ver)
	}
	return installPrebuilt(lang, ver, dist)
}

// installPythonByPlatform Unix 走源码静态编译，Windows 走官方独立发行包。
// Windows 没有 make / configure，本地也没有 MSVC 工具链，源码编译这条路走不通。
func installPythonByPlatform(ver string) error {
	p, err := hostPlatform()
	if err != nil {
		return err
	}
	if p.os == "windows" {
		return installPythonWindows(ver)
	}
	return installPython(ver)
}

// installPrebuilt 拉取官方预编译包并部署（node / go / java / rust）
func installPrebuilt(lang, ver, dist string) error {
	art, err := buildArtifact(lang, ver, dist)
	if err != nil {
		return err
	}

	tmp, err := tmpRoot()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return err
	}

	pkgPath := filepath.Join(tmp, sanitizeFileName(art.fileName))
	say("install_download", art.url)
	if err := downloadFile(art.url, pkgPath); err != nil {
		return err
	}

	if err := verifyArtifact(art, pkgPath); err != nil {
		return err
	}

	dir, err := versionDir(lang, ver)
	if err != nil {
		return err
	}

	switch art.kind {
	case "rust-standalone":
		// install.sh 会把路径写进产物，因此就地安装到最终目录
		if err := installRustStandalone(art, pkgPath, dir, tmp); err != nil {
			cleanupHalfDone(dir)
			return err
		}
	case "rust-msi":
		if err := installRustMSI(pkgPath, dir); err != nil {
			cleanupHalfDone(dir)
			return err
		}
	default:
		// 其余语言先落到暂存目录，校验通过后再改名，避免半成品污染 versions
		staging := filepath.Join(tmp, fmt.Sprintf("%s-%s-%d%s", lang, ver, os.Getpid(), stagingSuffix))
		if err := os.RemoveAll(staging); err != nil {
			return err
		}
		defer os.RemoveAll(staging)

		say("install_extract", staging)
		var extractErr error
		if art.kind == "zip" {
			extractErr = extractZip(pkgPath, staging, art.strip)
		} else {
			extractErr = extractTarGz(pkgPath, staging, art.strip)
		}
		if extractErr != nil {
			return extractErr
		}

		if err := verifyRuntime(lang, staging, false); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
			return err
		}
		if err := os.Rename(staging, dir); err != nil {
			return errf("err_deploy", err)
		}
	}

	postInstallHook(lang, dir)
	if err := verifyRuntime(lang, dir, true); err != nil {
		cleanupHalfDone(dir)
		return err
	}
	_ = os.Remove(pkgPath)

	say("install_success", lang, ver, dir)
	printBinHint(lang, dir)
	say("install_global_hint", lang, ver)
	return nil
}

// installRustStandalone 解压官方独立发行包，执行包内自带的 install.sh 落到目标目录。
// 独立发行包是 Rust 官方提供的解压即安装方案：产物自带 rpath，可整体搬家，
// 不引入 rustup，运行时也不需要任何额外环境变量。
func installRustStandalone(art artifact, pkgPath, dir, tmp string) error {
	srcRoot := filepath.Join(tmp, fmt.Sprintf("rust-src-%s-%d", art.extra, os.Getpid()))
	if err := os.RemoveAll(srcRoot); err != nil {
		return err
	}
	defer os.RemoveAll(srcRoot)

	say("install_rust_extract")
	if err := extractTarGz(pkgPath, srcRoot, 0); err != nil {
		return err
	}

	distRoot := filepath.Join(srcRoot, strings.TrimSuffix(art.fileName, ".tar.gz"))
	script := filepath.Join(distRoot, "install.sh")
	if _, err := os.Stat(script); err != nil {
		return errf("err_rust_layout", distRoot)
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	say("install_rust_install", dir)

	cmd := exec.Command(script, "--prefix="+dir, "--disable-ldconfig")
	cmd.Dir = distRoot
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return errf("err_rust_script", err)
	}
	return nil
}

// installRustMSI Windows 使用官方 MSI 静默安装到指定目录
func installRustMSI(pkgPath, dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	say("install_msi", dir)

	cmd := exec.Command("msiexec", "/i", pkgPath, "INSTALLDIR="+dir, "/qn", "/norestart")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return errf("err_msi_fail", err)
	}

	// msiexec 可能提前返回，等产物真正落盘再继续
	p, err := hostPlatform()
	if err != nil {
		return err
	}
	runtimeBin := filepath.Join(dir, p.runtimeBinCandidates("rust")[0])
	for i := 0; i < 30; i++ {
		if _, err := os.Stat(runtimeBin); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return errf("err_msi_no_binary", runtimeBin)
}

// installPython 源码静态编译方案（v0.3 固定，不引入 python-build-standalone）
func installPython(ver string) error {
	if err := requireBuildToolchain(); err != nil {
		return err
	}
	dir, err := versionDir("python", ver)
	if err != nil {
		return err
	}

	plan, err := newPythonBuildPlan(dir)
	if err != nil {
		return err
	}

	say("install_python_title")
	for _, n := range plan.notes {
		say("install_python_note", n)
	}
	say("install_python_slow")
	say("install_python_footer")

	tmp, err := tmpRoot()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return err
	}

	tarName := fmt.Sprintf("Python-%s.tgz", ver)
	srcURL := fmt.Sprintf("https://www.python.org/ftp/python/%s/%s", ver, tarName)
	tarPath := filepath.Join(tmp, tarName)

	say("install_python_src_download", srcURL)
	if err := downloadFile(srcURL, tarPath); err != nil {
		return err
	}

	if err := verifyArtifact(artifact{
		checksumURL:      fmt.Sprintf("https://www.python.org/ftp/python/%s/SHA256SUMS", ver),
		checksumKey:      tarName,
		checksumOptional: true,
	}, tarPath); err != nil {
		return err
	}

	srcParent := filepath.Join(tmp, fmt.Sprintf("python-src-%s-%d", ver, os.Getpid()))
	if err := os.RemoveAll(srcParent); err != nil {
		return err
	}
	defer os.RemoveAll(srcParent)

	say("install_python_src_extract")
	if err := extractTarGz(tarPath, srcParent, 0); err != nil {
		return err
	}

	srcDir := filepath.Join(srcParent, fmt.Sprintf("Python-%s", ver))
	if _, err := os.Stat(srcDir); err != nil {
		return errf("err_src_layout", srcDir)
	}

	// 直接安装到最终目录：prefix 会编译进解释器，不能先装暂存目录再改名。
	// 因此任何一步失败都必须清理半成品，防止损坏缓存残留。
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := runPythonBuild(srcDir, plan); err != nil {
		cleanupHalfDone(dir)
		return err
	}
	_ = os.Remove(tarPath)

	say("install_success", "python", ver, dir)
	printBinHint("python", dir)
	say("install_global_hint", "python", ver)
	return nil
}

// ============================================================
// Windows Python：CPython 官方独立发行包（python-build-standalone）
// ============================================================

// pbsLatestAPI 是 python-build-standalone 的最新发布信息。
// 该发布下同时挂着多个 Python 小版本的 Windows 构建产物（install_only 变体）。
const pbsLatestAPI = "https://api.github.com/repos/astral-sh/python-build-standalone/releases/latest"

type pbsAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type pbsRelease struct {
	Assets []pbsAsset `json:"assets"`
}

// pickPythonWindowsAsset 从发布资源里挑出「指定版本 + 指定目标三元组 + install_only」的包。
// install_only_stripped 体积更小但缺头文件与静态库，装 venv / 做 C 扩展会踩坑，因此排除。
func pickPythonWindowsAsset(assets []pbsAsset, ver, triple string) (string, error) {
	prefix := "cpython-" + ver + "+"
	suffix := "-" + triple + "-install_only.tar.gz"
	for _, a := range assets {
		if strings.HasPrefix(a.Name, prefix) && strings.HasSuffix(a.Name, suffix) {
			return a.URL, nil
		}
	}
	return "", errf("err_pbs_no_asset", ver, triple)
}

func installPythonWindows(ver string) error {
	p, err := hostPlatform()
	if err != nil {
		return err
	}
	if p.pyTriple == "" {
		return errf("err_pbs_no_triple")
	}

	say("python_win_title")
	say("python_win_note1")
	say("python_win_note2")
	say("python_win_footer")

	say("python_win_query")
	body, err := fetchText(pbsLatestAPI)
	if err != nil {
		return errf("err_pbs_query", err)
	}
	var rel pbsRelease
	if err := json.Unmarshal([]byte(body), &rel); err != nil {
		return errf("err_pbs_parse", err)
	}
	assetURL, err := pickPythonWindowsAsset(rel.Assets, ver, p.pyTriple)
	if err != nil {
		return err
	}

	tmp, err := tmpRoot()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return err
	}
	pkgName := assetURL[strings.LastIndex(assetURL, "/")+1:]
	pkgPath := filepath.Join(tmp, sanitizeFileName(pkgName))

	say("install_download", assetURL)
	if err := downloadFile(assetURL, pkgPath); err != nil {
		return err
	}
	say("checksum_no_file")

	dir, err := versionDir("python", ver)
	if err != nil {
		return err
	}
	staging := filepath.Join(tmp, fmt.Sprintf("python-%s-%d%s", ver, os.Getpid(), stagingSuffix))
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	say("install_extract", staging)
	if err := extractTarGz(pkgPath, staging, 1); err != nil {
		return err
	}
	if err := verifyRuntime("python", staging, false); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return err
	}
	if err := os.Rename(staging, dir); err != nil {
		return errf("err_deploy", err)
	}
	if err := verifyRuntime("python", dir, true); err != nil {
		cleanupHalfDone(dir)
		return err
	}
	_ = os.Remove(pkgPath)

	say("install_success", "python", ver, dir)
	printBinHint("python", dir)
	say("install_global_hint", "python", ver)
	return nil
}

func runPythonBuild(srcDir string, plan pythonBuildPlan) error {
	jobs := strconv.Itoa(makeJobs())
	say("install_python_configure")
	conf := exec.Command("./configure", plan.configureArgs...)
	conf.Dir = srcDir
	conf.Env = append(os.Environ(), plan.env...)
	conf.Stdout = os.Stdout
	conf.Stderr = os.Stderr
	if err := conf.Run(); err != nil {
		return errf("err_configure", err)
	}

	say("install_python_make", jobs)
	make := exec.Command("make", "-j"+jobs)
	make.Dir = srcDir
	make.Env = append(os.Environ(), plan.env...)
	make.Stdout = os.Stdout
	make.Stderr = os.Stderr
	if err := make.Run(); err != nil {
		return errf("err_make", err)
	}

	say("install_python_install")
	install := exec.Command("make", "install")
	install.Dir = srcDir
	install.Env = append(os.Environ(), plan.env...)
	install.Stdout = os.Stdout
	install.Stderr = os.Stderr
	if err := install.Run(); err != nil {
		return errf("err_make_install", err)
	}
	return nil
}

// cleanupHalfDone 清理编译/安装失败留下的半成品目录
func cleanupHalfDone(dir string) {
	if err := ensureInsideNop(dir); err != nil {
		say("cleanup_refuse", err)
		return
	}
	say("cleanup_start", dir)
	if err := os.RemoveAll(dir); err != nil {
		say("cleanup_fail", dir, err)
		return
	}
	say("cleanup_done")
}

// verifyRuntime 安装收尾校验：确认可执行文件存在且能正常输出版本。
// verbose=false 用于暂存目录的预检，避免与最终校验重复打印。
func verifyRuntime(lang, dir string, verbose bool) error {
	p, err := hostPlatform()
	if err != nil {
		return err
	}
	for _, rel := range p.runtimeBinCandidates(lang) {
		bin := filepath.Join(dir, rel)
		if _, err := os.Stat(bin); err != nil {
			continue
		}
		out, err := exec.Command(bin, p.versionArgs(lang)...).CombinedOutput()
		if err != nil {
			// JDK 8 及更早版本只支持 -version
			if out, err = exec.Command(bin, "-version").CombinedOutput(); err != nil {
				return errf("err_verify_binary", err, strings.TrimSpace(string(out)))
			}
		}
		if verbose {
			say("verify_pass", firstLine(string(out)))
		}
		return nil
	}
	return errf("err_no_runtime", dir, strings.Join(p.runtimeBinCandidates(lang), " / "))
}

// locateRuntime 返回已安装运行时里真正可用的可执行文件绝对路径
func locateRuntime(lang, dir string) (string, bool) {
	p, err := hostPlatform()
	if err != nil {
		return "", false
	}
	for _, rel := range p.runtimeBinCandidates(lang) {
		bin := filepath.Join(dir, rel)
		if _, err := os.Stat(bin); err == nil {
			return bin, true
		}
	}
	return "", false
}

func printBinHint(lang, dir string) {
	bin, ok := locateRuntime(lang, dir)
	if !ok {
		return
	}
	binDir := filepath.Dir(bin)
	say("install_bin_hint", binDir)
	say("install_path_hint", binDir)
}

// selectJavaDistro 选择 JDK 发行版：
// --dist 显式指定优先；交互终端弹菜单；CI 非交互环境直接用默认发行版，绝不阻塞。
func selectJavaDistro(dist string) (string, error) {
	if dist != "" {
		d := strings.ToLower(strings.TrimSpace(dist))
		for _, item := range javaDistros {
			if item.id == d {
				return item.id, nil
			}
		}
		ids := make([]string, 0, len(javaDistros))
		for _, item := range javaDistros {
			ids = append(ids, item.id)
		}
		return "", errf("err_unsupported_dist", dist, strings.Join(ids, " / "))
	}
	if !isInteractive() {
		say("jdk_ci_default", defaultJavaDistro)
		return defaultJavaDistro, nil
	}

	say("jdk_select_prompt")
	for i, item := range javaDistros {
		mark := " "
		if item.id == defaultJavaDistro {
			mark = "*"
		}
		say("jdk_menu_item", mark, i+1, item.name, item.note)
	}

	line, err := readTTYLine(sayText("jdk_input_prompt", defaultJavaDistro))
	if err != nil || line == "" {
		say("jdk_use_default", defaultJavaDistro)
		return defaultJavaDistro, nil
	}

	idx, err := strconv.Atoi(line)
	if err != nil || idx < 1 || idx > len(javaDistros) {
		say("jdk_invalid", defaultJavaDistro)
		return defaultJavaDistro, nil
	}
	return javaDistros[idx-1].id, nil
}
