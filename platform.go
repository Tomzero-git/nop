package main
/*
platform.go —— 平台专属层
职责：收拢全部操作系统差异。core.go 只调用本文件暴露的函数，
业务逻辑里不出现 runtime.GOOS / runtime.GOARCH 分支。
本文件包含：
  1. 各语言官方发行包的 OS / 架构命名映射
  2. 全局版本切换：Linux/macOS 软链接（Windows推迟到v0.4，已移除）
  3. macOS 隔离属性（com.apple.quarantine）清除
  4. Python 源码编译环境：工具链检查、静态链接参数
  5. 交互式终端检测与输入（优先 /dev/tty，避免管道安装时 read 失效）
*/
import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// hostPlatform 结果缓存，避免每次调用重复计算
var (
	cachedPlatform platform
	platformErr    error
	platformOnce   sync.Once
)

// ============================================================
// 1. 平台信息：各语言官方发行包的 OS / 架构命名
// ============================================================
// platform 汇总当前主机在各个上游发行渠道里的命名。
// 不同生态命名习惯完全不同（node 用 linux/x64，go 用 linux/amd64，
// Adoptium 用 mac/aarch64...），统一在这里一次性映射，core 层只取字段。
// 注意：v0.3 仅支持 linux / darwin，Windows 移至 v0.4
type platform struct {
	os   string // linux / darwin
	arch string // amd64 / arm64

	nodeOS   string // linux / darwin
	nodeArch string // x64 / arm64

	goOS   string // linux / darwin
	goArch string // amd64 / arm64

	adoptiumOS   string // linux / mac
	adoptiumArch string // x64 / aarch64

	correttoOS   string // linux / macos
	correttoArch string // x64 / aarch64

	azulOS   string // linux / macos
	azulArch string // x64 / arm

	graalOS   string // linux / macos
	graalArch string // x64 / aarch64

	rustTriple string // x86_64‑unknown‑linux‑gnu / aarch64‑apple‑darwin 等
	archiveExt string // tar.gz
}

func hostPlatform() (platform, error) {
	platformOnce.Do(func() {
		buildHostPlatform(&cachedPlatform)
	})
	return cachedPlatform, platformErr
}

func buildHostPlatform(p *platform) {
	p.os = runtime.GOOS
	p.arch = runtime.GOARCH

	unsupported := false
	switch runtime.GOARCH {
	case "amd64":
		p.nodeArch = "x64"
		p.goArch = "amd64"
		p.adoptiumArch = "x64"
		p.correttoArch = "x64"
		p.azulArch = "x64"
		p.graalArch = "x64"
	case "arm64":
		p.nodeArch = "arm64"
		p.goArch = "arm64"
		p.adoptiumArch = "aarch64"
		p.correttoArch = "aarch64"
		p.azulArch = "arm"
		p.graalArch = "aarch64"
	default:
		unsupported = true
	}

	if !unsupported {
		switch runtime.GOOS {
		case "linux":
			p.nodeOS, p.goOS = "linux", "linux"
			p.adoptiumOS, p.correttoOS, p.azulOS, p.graalOS = "linux", "linux", "linux", "linux"
			if p.arch == "arm64" {
				p.rustTriple = "aarch64-unknown-linux-gnu"
			} else {
				p.rustTriple = "x86_64-unknown-linux-gnu"
			}
			p.archiveExt = "tar.gz"

		case "darwin":
			p.nodeOS, p.goOS = "darwin", "darwin"
			p.adoptiumOS, p.correttoOS, p.azulOS, p.graalOS = "mac", "macos", "macos", "macos"
			if p.arch == "arm64" {
				p.rustTriple = "aarch64-apple-darwin"
			} else {
				p.rustTriple = "x86_64-apple-darwin"
			}
			p.archiveExt = "tar.gz"

		default:
			unsupported = true
		}
	}

	if unsupported {
		// 缓存不支持的平台信息到 module-level 变量，由 hostPlatform 返回错误
		platformErr = fmt.Errorf("不支持的平台：%s/%s（nop v0.3 仅支持 linux/darwin on amd64/arm64；Windows 计划 v0.4）", runtime.GOOS, runtime.GOARCH)
	}
}

// hostOSArch 返回当前运行时的 os/arch，供 --version 在 ldflags 未注入时兜底
func hostOSArch() (string, string) {
	return runtime.GOOS, runtime.GOARCH
}

// archiveKind 把扩展名归一为内部归档类型
func (p platform) archiveKind() string {
	return "targz"
}

// runtimeBinCandidates 返回某语言可执行文件相对安装目录的候选路径。
// macOS 的 JDK 采用 Contents/Home 布局，与其他平台不同。
func (p platform) runtimeBinCandidates(lang string) []string {
	switch lang {
	case "node":
		return []string{filepath.Join("bin", "node")}
	case "go":
		return []string{filepath.Join("bin", "go")}
	case "python":
		return []string{filepath.Join("bin", "python3"), filepath.Join("bin", "python")}
	case "java":
		return []string{
			filepath.Join("bin", "java"),
			filepath.Join("Contents", "Home", "bin", "java"),
		}
	case "rust":
		return []string{filepath.Join("bin", "rustc")}
	}
	return nil
}

// versionArgs 返回查询运行时版本的参数。
// 注意 go 的写法是 "go version"，不支持 --version。
func (p platform) versionArgs(lang string) []string {
	if lang == "go" {
		return []string{"version"}
	}
	return []string{"--version"}
}

// makeJobs 返回源码编译并发度
func makeJobs() int {
	n := runtime.NumCPU()
	if n < 1 {
		return 1
	}
	return n
}

// ============================================================
// 2. 全局版本切换：Linux/macOS 原生软链接
// ============================================================

// createVersionLink 创建符号链接 linkPath → target
func createVersionLink(target, linkPath string) error {
	if err := os.MkdirAll(filepath.Dir(linkPath), 0755); err != nil {
		return err
	}
	_ = os.Remove(linkPath)
	return os.Symlink(target, linkPath)
}

// isLink 判断是否符号链接
func isLink(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeSymlink != 0
}

// removeVersionLink 仅删除符号链接本身，不触碰目标目录
func removeVersionLink(linkPath string) error {
	if !isLink(linkPath) {
		return fmt.Errorf("拒绝删除：%s 不是符号链接", linkPath)
	}
	return os.Remove(linkPath)
}

// linkTarget 读取符号链接指向路径（统一返回绝对路径）。
// 不混用 Readlink 的原始值与 EvalSymlinks 的规范化值，
// 避免 currentVersion 中 filepath.Base 取到错误结果。
func linkTarget(linkPath string) (string, error) {
	return filepath.EvalSymlinks(linkPath)
}

// ============================================================
// 3. macOS 隔离属性清除
// ============================================================

// postInstallHook 安装完成后的平台专属收尾。
// macOS 会给下载产物打上 com.apple.quarantine，不清除会被 Gatekeeper 拦截。
func postInstallHook(lang, dir string) {
	if runtime.GOOS != "darwin" {
		return
	}
	if _, err := exec.LookPath("xattr"); err != nil {
		return
	}
	fmt.Printf("→ 清除 macOS 隔离属性：%s\n", dir)
	if out, err := exec.Command("xattr", "-cr", dir).CombinedOutput(); err != nil {
		fmt.Printf("⚠️  清除隔离属性失败，可手动执行：xattr -cr %s\n   %v %s\n",
			dir, err, strings.TrimSpace(string(out)))
		return
	}
	fmt.Println("✅ 隔离属性已清除")
}

// ============================================================
// 4. Python 源码编译环境
// ============================================================

type pythonBuildPlan struct {
	configureArgs []string
	env           []string
	notes         []string
}

// newPythonBuildPlan 返回当前平台的 Python 编译方案。
// 目标：尽量把 ssl / zlib 静态内置，降低对宿主动态库的依赖。
func newPythonBuildPlan(prefix string) (pythonBuildPlan, error) {
	switch runtime.GOOS {
	case "darwin":
		// Apple 不提供 libc 静态库，无法完全静态链接，退化为 rpath 绑定安装目录内的 lib
		return pythonBuildPlan{
			configureArgs: []string{"--prefix=" + prefix, "--with-ensurepip=install"},
			env:           []string{"LDFLAGS=-Wl,-rpath," + filepath.Join(prefix, "lib")},
			notes:         []string{"macOS 不提供静态 libc，无法完全静态链接；已使用 rpath 绑定安装目录内的 lib"},
		}, nil
	case "linux":
		plan := pythonBuildPlan{
			configureArgs: []string{"--prefix=" + prefix, "--with-ensurepip=install"},
		}
		if flags, libs := staticLinkFlags(); flags != "" {
			plan.env = append(plan.env, "LDFLAGS="+flags)
			plan.notes = append(plan.notes, "已静态内置："+strings.Join(libs, "、"))
		} else {
			plan.notes = append(plan.notes,
				"未找到静态库（libssl.a / libcrypto.a / libz.a），回退为动态链接",
				"如需更静态的产物：Debian/Ubuntu 执行 sudo apt install libssl-dev zlib1g-dev 后重装")
		}
		return plan, nil
	default:
		return pythonBuildPlan{}, fmt.Errorf("当前系统不支持 Python 源码编译")
	}
}

// staticLinkFlags 探测系统静态库，生成 ssl / zlib 的静态链接参数。
// 只有 libssl.a、libcrypto.a、libz.a 三者齐全时才静态链接 ssl
// （OpenSSL 依赖 zlib 的压缩符号，缺一会在链接期炸掉）。
func staticLinkFlags() (string, []string) {
	dirs := systemLibDirs()
	hasZ := findLib(dirs, "libz.a")
	hasSSL := findLib(dirs, "libssl.a") && findLib(dirs, "libcrypto.a")

	switch {
	case hasSSL && hasZ:
		return "-Wl,-Bstatic -lssl -lcrypto -lz -Wl,-Bdynamic", []string{"OpenSSL", "zlib"}
	case hasZ:
		return "-Wl,-Bstatic -lz -Wl,-Bdynamic", []string{"zlib"}
	}
	return "", nil
}

func findLib(dirs []string, name string) bool {
	for _, d := range dirs {
		if fi, err := os.Stat(filepath.Join(d, name)); err == nil && !fi.IsDir() {
			return true
		}
	}
	return false
}

func systemLibDirs() []string {
	dirs := []string{"/usr/local/lib", "/usr/lib64", "/usr/lib", "/lib64", "/lib"}
	if out, err := exec.Command("gcc", "-dumpmachine").Output(); err == nil {
		if triple := strings.TrimSpace(string(out)); triple != "" {
			dirs = append(dirs, filepath.Join("/usr/lib", triple), filepath.Join("/lib", triple))
		}
	}
	if out, err := exec.Command("gcc", "-print-search-dirs").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.HasPrefix(line, "libraries:") {
				continue
			}
			for _, d := range strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "libraries:")), ":") {
				if d = strings.TrimPrefix(d, "="); strings.HasPrefix(d, "/") {
					dirs = append(dirs, d)
				}
			}
		}
	}
	return dirs
}

// requireBuildToolchain 检查源码编译所需的工具链
func requireBuildToolchain() error {
	missing := []string{}
	if !hasCommand("make") {
		missing = append(missing, "make")
	}
	hasCC := false
	for _, c := range []string{"gcc", "cc", "clang"} {
		if hasCommand(c) {
			hasCC = true
			break
		}
	}
	if !hasCC {
		missing = append(missing, "C 编译器(gcc/cc/clang)")
	}
	if len(missing) == 0 {
		return nil
	}
	fmt.Println("===== 缺少 Python 源码编译工具链 =====")
	fmt.Printf("缺失：%s\n", strings.Join(missing, "、"))
	switch runtime.GOOS {
	case "darwin":
		fmt.Println("执行：xcode-select --install")
	case "linux":
		fmt.Println("Debian / Ubuntu：")
		fmt.Println("  sudo apt install gcc make zlib1g-dev libssl-dev libbz2-dev libreadline-dev libsqlite3-dev")
		fmt.Println("Rocky / CentOS / RHEL：")
		fmt.Println("  sudo dnf install gcc make zlib-devel openssl-devel bzip2-devel readline-devel sqlite-devel")
	}
	fmt.Println("======================================")
	return fmt.Errorf("编译工具链缺失：%s", strings.Join(missing, "、"))
}

// hasCommand 用 LookPath 判断命令是否存在。
func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ============================================================
// 5. 交互式终端检测与输入（Linux/macOS 使用 /dev/tty）
// ============================================================

// isInteractive 判断是否处于可交互终端。
// CI / 管道场景返回 false，交互走默认，不阻塞流水线
func isInteractive() bool {
	f, err := openTTY()
	if err != nil {
		return false
	}
	if f != os.Stdin {
		_ = f.Close()
	}
	return true
}

func openTTY() (*os.File, error) {
	return os.Open("/dev/tty")
}

// readTTYLine 优先读取 /dev/tty，避免 curl|bash 管道时 stdin 被占
func readTTYLine(prompt string) (string, error) {
	f, err := openTTY()
	if err != nil {
		return "", err
	}
	if f != os.Stdin {
		defer f.Close()
	}
	fmt.Print(prompt)
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
