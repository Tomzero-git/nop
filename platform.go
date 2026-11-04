package main

/*
platform.go —— 平台专属层（通用部分）
职责：收拢全部操作系统差异。core.go 只调用本文件暴露的函数，
业务逻辑里不出现 runtime.GOOS / runtime.GOARCH 分支。
本文件包含：
  1. 各语言官方发行包的 OS / 架构命名映射
  2. 可执行文件布局（Unix 的 bin/ 与 Windows 的根目录 .exe）
  3. macOS 隔离属性（com.apple.quarantine）清除
  4. Python 源码编译环境：工具链检查、静态链接参数

链接操作与终端交互因平台差异过大，分别放在：
  platform_unix.go    —— 符号链接 + /dev/tty
  platform_windows.go —— mklink /D + CONIN$
*/
import (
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
type platform struct {
	os   string // linux / darwin / windows
	arch string // amd64 / arm64

	nodeOS   string // linux / darwin / win
	nodeArch string // x64 / arm64

	goOS   string // linux / darwin / windows
	goArch string // amd64 / arm64

	adoptiumOS   string // linux / mac / windows
	adoptiumArch string // x64 / aarch64

	correttoOS   string // linux / macos / windows
	correttoArch string // x64 / aarch64

	azulOS   string // linux / macos / windows
	azulArch string // x64 / arm / aarch64

	graalOS   string // linux / macos / windows
	graalArch string // x64 / aarch64

	rustTriple string // x86_64-unknown-linux-gnu / aarch64-apple-darwin / x86_64-pc-windows-msvc
	pyTriple   string // Windows 上 Python 独立发行包使用的目标三元组

	archiveExt string // 通用归档扩展名：tar.gz / zip
	nodeExt    string // node 单独一套：官方 Windows 只发 zip
	binExt     string // 可执行文件后缀：Unix 为空，Windows 为 .exe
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
			p.archiveExt, p.nodeExt = "tar.gz", "tar.gz"

		case "darwin":
			p.nodeOS, p.goOS = "darwin", "darwin"
			p.adoptiumOS, p.correttoOS, p.azulOS, p.graalOS = "mac", "macos", "macos", "macos"
			if p.arch == "arm64" {
				p.rustTriple = "aarch64-apple-darwin"
			} else {
				p.rustTriple = "x86_64-apple-darwin"
			}
			p.archiveExt, p.nodeExt = "tar.gz", "tar.gz"

		case "windows":
			// node 官方 Windows 包命名：node-v22.0.0-win-x64.zip（压缩包根目录内直接是 node.exe）
			p.nodeOS, p.goOS = "win", "windows"
			p.adoptiumOS, p.correttoOS, p.azulOS, p.graalOS = "windows", "windows", "windows", "windows"
			// Azul 的 Windows 包用 aarch64 而不是 arm
			if p.arch == "arm64" {
				p.azulArch = "aarch64"
				p.rustTriple = "aarch64-pc-windows-msvc"
			} else {
				p.rustTriple = "x86_64-pc-windows-msvc"
			}
			p.pyTriple = p.rustTriple
			p.archiveExt, p.nodeExt = "zip", "zip"
			p.binExt = ".exe"

		default:
			unsupported = true
		}
	}

	if unsupported {
		// 缓存不支持的平台信息到 module-level 变量，由 hostPlatform 返回错误
		platformErr = errf("err_platform", runtime.GOOS, runtime.GOARCH)
	}
}

// hostOSArch 返回当前运行时的 os/arch，供 --version 在 ldflags 未注入时兜底
func hostOSArch() (string, string) {
	return runtime.GOOS, runtime.GOARCH
}

// archiveKind 把扩展名归一为内部归档类型
func (p platform) archiveKind() string {
	if p.archiveExt == "zip" {
		return "zip"
	}
	return "targz"
}

// runtimeBinCandidates 返回某语言可执行文件相对安装目录的候选路径。
// Unix 普遍是 bin/xxx；Windows 的 node 与 Python 独立包把 .exe 直接放在根目录；
// macOS 的 JDK 采用 Contents/Home 布局，与其他平台不同。
func (p platform) runtimeBinCandidates(lang string) []string {
	switch lang {
	case "node":
		if p.os == "windows" {
			return []string{"node" + p.binExt}
		}
		return []string{filepath.Join("bin", "node")}
	case "go":
		return []string{filepath.Join("bin", "go"+p.binExt)}
	case "python":
		if p.os == "windows" {
			return []string{"python" + p.binExt}
		}
		return []string{filepath.Join("bin", "python3"), filepath.Join("bin", "python")}
	case "java":
		if p.os == "windows" {
			return []string{filepath.Join("bin", "java"+p.binExt)}
		}
		return []string{
			filepath.Join("bin", "java"),
			filepath.Join("Contents", "Home", "bin", "java"),
		}
	case "rust":
		return []string{filepath.Join("bin", "rustc"+p.binExt)}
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
	say("mac_quarantine", dir)
	if out, err := exec.Command("xattr", "-cr", dir).CombinedOutput(); err != nil {
		say("mac_quarantine_fail", dir, err, strings.TrimSpace(string(out)))
		return
	}
	say("mac_quarantine_ok")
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
// Windows 没有 make，走独立发行包（installPythonWindows），不走这里。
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
		return pythonBuildPlan{}, errf("err_platform_short")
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
	say("toolchain_missing_title")
	say("toolchain_missing_list", strings.Join(missing, "、"))
	switch runtime.GOOS {
	case "darwin":
		say("toolchain_mac_hint")
	case "linux":
		say("toolchain_deb_hint1")
		say("toolchain_rhel_hint1")
	}
	say("toolchain_footer")
	return errf("err_toolchain_missing", strings.Join(missing, "、"))
}

// hasCommand 用 LookPath 判断命令是否存在。
func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ============================================================
// 5. 交互式终端检测（具体打开方式见 platform_unix.go / platform_windows.go）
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
