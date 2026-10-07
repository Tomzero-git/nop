package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// hasCommand 用 LookPath 判断命令是否存在于 PATH。
// 注意：不能用 exec.Command("command", "-v", name)，
// 因为 "command" 是 shell 内建命令，不是可执行程序。
func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func getNopRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".nop"), nil
}

// downloadFile 下载 url 到 destPath。
// 若 HTTP 状态码非 200，返回错误；同时检查响应体拷贝错误。
func downloadFile(url, destPath string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("http状态码：%d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return nil
}

// safeJoin 防止 tar 解压时路径穿越（../ 逃逸 targetDir）。
func safeJoin(targetDir, name string) (string, error) {
	cleanTarget := filepath.Clean(targetDir)
	fullPath := filepath.Clean(filepath.Join(cleanTarget, name))
	if fullPath != cleanTarget &&
		!strings.HasPrefix(fullPath, cleanTarget+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法路径: %s", name)
	}
	return fullPath, nil
}

// tarFileMode 从 tar header 中取完整权限位（含 setuid/setgid/sticky）。
// 使用 0o7777 而非 0o777，目的是无损还原归档里记录的权限。
func tarFileMode(h *tar.Header) os.FileMode {
	return os.FileMode(h.Mode) & 0o7777
}

// writeFileFromTar 从 tarReader 读取普通文件写入 fullPath，
// 按 tar header 的 mode 建立文件，并在写完后显式 Chmod 以绕开 umask，
// 保证可执行位（如 bin/node、bin/go 的 0755）被精确还原。
func writeFileFromTar(tarReader *tar.Reader, fullPath string, mode os.FileMode) error {
	outFile, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(outFile, tarReader)
	closeErr := outFile.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Chmod(fullPath, mode)
}

// extractTarGz 解压 tar.gz 到 targetDir，保留目录/普通文件/符号链接/硬链接，
// 并按 tar header 精确还原权限位。
func extractTarGz(srcFile, targetDir string) error {
	reader, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer reader.Close()

	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		fullPath, err := safeJoin(targetDir, header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			mode := tarFileMode(header)
			if err := os.MkdirAll(fullPath, mode); err != nil {
				return err
			}
			// MkdirAll 对已存在目录不改权限，显式 Chmod 保证与 tar 一致
			if err := os.Chmod(fullPath, mode); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			if err := writeFileFromTar(tarReader, fullPath, tarFileMode(header)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// node 官方包中 bin/npm 等是符号链接，必须保留。
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Symlink(header.Linkname, fullPath); err != nil {
				return err
			}
		case tar.TypeLink:
			// 硬链接：tar 里 Linkname 是相对归档根的路径。
			linkTarget, err := safeJoin(targetDir, header.Linkname)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Link(linkTarget, fullPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// extractGoSDK 解压 go SDK 包，剥掉顶层 go/ 前缀，
// 并按 tar header 精确还原权限位（bin/go、bin/gofmt 保持 0755）。
func extractGoSDK(srcFile, targetDir string) error {
	reader, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer reader.Close()

	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		name := strings.TrimPrefix(header.Name, "go/")
		if name == "" {
			continue
		}
		fullPath, err := safeJoin(targetDir, name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			mode := tarFileMode(header)
			if err := os.MkdirAll(fullPath, mode); err != nil {
				return err
			}
			if err := os.Chmod(fullPath, mode); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			if err := writeFileFromTar(tarReader, fullPath, tarFileMode(header)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Symlink(header.Linkname, fullPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// extractNode 解压 node 官方包，剥掉顶层 node-v{ver}-linux-x64/ 前缀，
// 并按 tar header 精确还原权限位，使 bin/node、bin/npm 保持可执行。
func extractNode(srcFile, targetDir, ver string) error {
	reader, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer reader.Close()

	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	prefix := fmt.Sprintf("node-v%s-linux-x64/", ver)

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		// 只处理顶层 node-vXXX-linux-x64/ 下的内容
		if !strings.HasPrefix(header.Name, prefix) {
			continue
		}
		name := strings.TrimPrefix(header.Name, prefix)
		if name == "" {
			continue
		}
		fullPath, err := safeJoin(targetDir, name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			mode := tarFileMode(header)
			if err := os.MkdirAll(fullPath, mode); err != nil {
				return err
			}
			if err := os.Chmod(fullPath, mode); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			if err := writeFileFromTar(tarReader, fullPath, tarFileMode(header)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// node 包里 bin/npm、bin/npx 是指向 ../lib/node_modules/npm/bin/... 的符号链接，
			// 必须保留，否则 npm/npx 不可用。
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Symlink(header.Linkname, fullPath); err != nil {
				return err
			}
		case tar.TypeLink:
			linkTarget, err := safeJoin(targetDir, strings.TrimPrefix(header.Linkname, prefix))
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Link(linkTarget, fullPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func calcFileSha256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func findSha256(shasumText, fileName string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(shasumText))
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		hash := parts[0]
		// 部分 shasum 文件名带前导 '*' 或 './'，做兼容
		name := strings.TrimPrefix(parts[1], "*")
		name = strings.TrimPrefix(name, "./")
		if name == fileName {
			return hash, nil
		}
	}
	return "", fmt.Errorf("在SHASUMS中找不到 %s", fileName)
}

func getDistro() string {
	content, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "unknown"
	}
	text := string(content)
	if strings.Contains(text, "ubuntu") || strings.Contains(text, "debian") {
		return "debian"
	}
	if strings.Contains(text, "centos") || strings.Contains(text, "rocky") ||
		strings.Contains(text, "rhel") || strings.Contains(text, "fedora") {
		return "rhel"
	}
	return "unknown"
}

// fetchText 拉取一个文本 URL，检查状态码后返回 body 字符串。
func fetchText(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// verifySha256 计算 filePath 的 sha256 并与 expectHash 比对。
func verifySha256(filePath, expectHash string) error {
	localHash, err := calcFileSha256(filePath)
	if err != nil {
		return fmt.Errorf("计算本地文件哈希失败：%w", err)
	}
	if localHash != expectHash {
		return fmt.Errorf("哈希校验不匹配！预期:%s 本地:%s", expectHash, localHash)
	}
	return nil
}

func handleInstall(args []string) {
	if len(args) < 3 {
		fmt.Println("用法：nop install <lang> <version> [--optimize]")
		fmt.Println("示例：nop install node 22.14.0")
		fmt.Println("示例：nop install python 3.12.7 --optimize")
		os.Exit(1)
	}
	lang := args[1]
	ver := args[2]

	switch lang {
	case "node":
		fmt.Printf("准备安装 node %s\n", ver)
		nopRoot, err := getNopRoot()
		if err != nil {
			fmt.Printf("获取nop根目录失败：%v\n", err)
			os.Exit(1)
		}
		installDir := filepath.Join(nopRoot, "versions", "node", ver)
		if _, err := os.Stat(installDir); err == nil {
			fmt.Printf("node %s 已经安装\n", ver)
			os.Exit(0)
		}
		url := fmt.Sprintf("https://nodejs.org/dist/v%s/node-v%s-linux-x64.tar.gz", ver, ver)
		tmpTar := filepath.Join(nopRoot, "tmp", fmt.Sprintf("node-%s.tar.gz", ver))
		_ = os.MkdirAll(filepath.Join(nopRoot, "tmp"), 0755)

		fmt.Printf("正在下载：%s\n", url)
		if err := downloadFile(url, tmpTar); err != nil {
			fmt.Printf("下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://nodejs.org/dist/v%s/SHASUMS256.txt", ver)
		shasumText, err := fetchText(shasumUrl)
		if err != nil {
			fmt.Printf("拉取SHASUMS失败：%v\n", err)
			os.Exit(1)
		}
		tarName := fmt.Sprintf("node-v%s-linux-x64.tar.gz", ver)
		expectHash, err := findSha256(shasumText, tarName)
		if err != nil {
			fmt.Printf("查找预期哈希失败：%v\n", err)
			os.Exit(1)
		}
		if err := verifySha256(tmpTar, expectHash); err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("开始解压")
		if err := extractNode(tmpTar, installDir, ver); err != nil {
			fmt.Printf("解压失败：%v\n", err)
			os.Exit(1)
		}
		os.Remove(tmpTar)

	case "go":
		fmt.Printf("准备安装 go SDK %s\n", ver)
		nopRoot, err := getNopRoot()
		if err != nil {
			fmt.Printf("获取nop根目录失败：%v\n", err)
			os.Exit(1)
		}
		installDir := filepath.Join(nopRoot, "versions", "go", ver)
		if _, err := os.Stat(installDir); err == nil {
			fmt.Printf("go %s 已经安装\n", ver)
			os.Exit(0)
		}
		url := fmt.Sprintf("https://dl.google.com/go/go%s.linux-amd64.tar.gz", ver, ver)
		tmpTar := filepath.Join(nopRoot, "tmp", fmt.Sprintf("go-%s.tar.gz", ver))
		_ = os.MkdirAll(filepath.Join(nopRoot, "tmp"), 0755)

		fmt.Printf("正在下载：%s\n", url)
		if err := downloadFile(url, tmpTar); err != nil {
			fmt.Printf("下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://dl.google.com/go/go%s.sha256", ver)
		shasumText, err := fetchText(shasumUrl)
		if err != nil {
			fmt.Printf("拉取sha256失败：%v\n", err)
			os.Exit(1)
		}
		expectHash := strings.TrimSpace(shasumText)
		if err := verifySha256(tmpTar, expectHash); err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("开始解压SDK")
		if err := extractGoSDK(tmpTar, installDir); err != nil {
			fmt.Printf("解压失败：%v\n", err)
			os.Exit(1)
		}
		os.Remove(tmpTar)

	case "python":
		optimize := false
		for _, arg := range args {
			if arg == "--optimize" {
				optimize = true
				break
			}
		}

		fmt.Printf("准备编译 python %s 源码\n", ver)
		if !hasCommand("gcc") || !hasCommand("make") {
			fmt.Println("===== 缺少编译必备工具链 =====")
			fmt.Println("提示：可手动安装，或者执行【nop deps python】一键安装依赖")
			fmt.Println("Debian / Ubuntu：")
			fmt.Println("sudo apt install gcc make zlib1g-dev libreadline-dev libsqlite3-dev libssl-dev libbz2-dev")
			fmt.Println("Rocky / CentOS / RHEL：")
			fmt.Println("sudo dnf install gcc make zlib-devel readline-devel sqlite-devel openssl-devel bzip2-devel")
			fmt.Println("==============================")
			os.Exit(1)
		}
		fmt.Println("💡 提示：已检测到 gcc 和 make。")
		fmt.Println("如果后续编译缺少ssl/sqlite等模块，请安装上面列出的开发库。")

		nopRoot, err := getNopRoot()
		if err != nil {
			fmt.Printf("获取nop根目录失败：%v\n", err)
			os.Exit(1)
		}
		installDir := filepath.Join(nopRoot, "versions", "python", ver)
		if _, err := os.Stat(installDir); err == nil {
			fmt.Printf("python %s 已经安装\n", ver)
			os.Exit(0)
		}

		tmpTar := filepath.Join(nopRoot, "tmp", fmt.Sprintf("python-%s.tar.gz", ver))
		_ = os.MkdirAll(filepath.Join(nopRoot, "tmp"), 0755)
		url := fmt.Sprintf("https://www.python.org/ftp/python/%s/Python-%s.tgz", ver, ver)

		fmt.Printf("正在下载CPython源码：%s\n", url)
		if err := downloadFile(url, tmpTar); err != nil {
			fmt.Printf("源码下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("源码下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://www.python.org/ftp/python/%s/SHA256SUMS", ver)
		shasumText, err := fetchText(shasumUrl)
		if err != nil {
			fmt.Printf("拉取SHA256SUMS失败：%v\n", err)
			os.Exit(1)
		}
		tarName := fmt.Sprintf("Python-%s.tgz", ver)
		expectHash, err := findSha256(shasumText, tarName)
		if err != nil {
			fmt.Printf("查找预期哈希失败：%v\n", err)
			os.Exit(1)
		}
		if err := verifySha256(tmpTar, expectHash); err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("源码解压开始")
		if err := extractTarGz(tmpTar, installDir); err != nil {
			fmt.Printf("源码解压失败：%v\n", err)
			os.Exit(1)
		}
		os.Remove(tmpTar)

		srcDir := filepath.Join(installDir, fmt.Sprintf("Python-%s", ver))
		fmt.Printf("准备进入源码目录：%s\n", srcDir)

		fmt.Println("正在执行 ./configure")
		confArgs := []string{"--prefix", installDir}
		if optimize {
			fmt.Println("🔔 开启优化编译 --enable-optimizations（编译耗时会大幅增加）")
			confArgs = append(confArgs, "--enable-optimizations")
		}
		cmdConf := exec.Command("./configure", confArgs...)
		cmdConf.Dir = srcDir
		cmdConf.Stdout = os.Stdout
		cmdConf.Stderr = os.Stderr
		if err := cmdConf.Run(); err != nil {
			fmt.Printf("configure 失败: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("正在执行 make")
		cmdMake := exec.Command("make")
		cmdMake.Dir = srcDir
		cmdMake.Stdout = os.Stdout
		cmdMake.Stderr = os.Stderr
		if err := cmdMake.Run(); err != nil {
			fmt.Printf("make 失败: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("正在执行 make install")
		cmdInstall := exec.Command("make", "install")
		cmdInstall.Dir = srcDir
		cmdInstall.Stdout = os.Stdout
		cmdInstall.Stderr = os.Stderr
		if err := cmdInstall.Run(); err != nil {
			fmt.Printf("make install 失败: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("✅ Python编译安装完成！")

	default:
		fmt.Printf("不支持的语言：%s\n", lang)
		os.Exit(1)
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("是否将此版本设置为全局？(y/n) ")
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input == "y" {
		handleGlobal([]string{"global", lang, ver})
	}
}

func handleDeps(args []string) {
	if len(args) < 2 {
		fmt.Println("用法：nop deps <lang>")
		fmt.Println("示例：nop deps python")
		os.Exit(1)
	}
	lang := args[1]

	switch lang {
	case "python":
		fmt.Println("=== Python编译依赖安装 ===")
		distro := getDistro()
		// 注意：exec.Command 是函数，类型必须是 *exec.Cmd
		var cmd *exec.Cmd

		switch distro {
		case "debian":
			fmt.Println("检测到 Debian / Ubuntu 系列")
			cmd = exec.Command("sudo", "apt", "install", "-y",
				"gcc", "make", "zlib1g-dev", "libreadline-dev",
				"libsqlite3-dev", "libssl-dev", "libbz2-dev")
		case "rhel":
			fmt.Println("检测到 RHEL / Rocky / CentOS / Fedora 系列")
			cmd = exec.Command("sudo", "dnf", "install", "-y",
				"gcc", "make", "zlib-devel", "readline-devel",
				"sqlite-devel", "openssl-devel", "bzip2-devel")
		default:
			fmt.Printf("❌ 不识别的发行版(%s)，无法自动安装依赖\n", distro)
			fmt.Println("手动安装参考：")
			fmt.Println("Debian/Ubuntu: sudo apt install gcc make zlib1g-dev libreadline-dev libsqlite3-dev libssl-dev libbz2-dev")
			fmt.Println("RHEL/Rocky: sudo dnf install gcc make zlib-devel readline-devel sqlite-devel openssl-devel bzip2-devel")
			os.Exit(1)
		}

		fmt.Println("⚠️  需要sudo权限，将会执行系统包安装")
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("确认继续？(y/n) ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		if input != "y" {
			fmt.Println("已取消")
			os.Exit(0)
		}

		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Printf("依赖安装失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("✅ Python编译依赖安装完成！")

	default:
		fmt.Printf("暂不支持 %s 的依赖安装\n", lang)
		os.Exit(1)
	}
}

func handleGlobal(args []string) {
	if len(args) < 3 {
		fmt.Println("用法：nop global <lang> <version>")
		os.Exit(1)
	}
	lang := args[1]
	ver := args[2]

	nopRoot, err := getNopRoot()
	if err != nil {
		fmt.Printf("获取nop根目录失败：%v\n", err)
		os.Exit(1)
	}
	versionDir := filepath.Join(nopRoot, "versions", lang, ver)
	linkPath := filepath.Join(nopRoot, "current", lang)

	if _, err := os.Stat(versionDir); err != nil {
		fmt.Printf("错误：%s %s 尚未安装！\n", lang, ver)
		os.Exit(1)
	}

	// 确保 ~/.nop/current 存在，否则 Symlink 会因父目录缺失而失败
	if err := os.MkdirAll(filepath.Dir(linkPath), 0755); err != nil {
		fmt.Printf("创建目录失败：%v\n", err)
		os.Exit(1)
	}

	if fi, err := os.Lstat(linkPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(linkPath); err != nil {
				fmt.Printf("删除旧软链接失败：%v\n", err)
				os.Exit(1)
			}
		} else {
			// 已存在但非软链接：拒绝覆盖，避免误删用户文件
			fmt.Printf("错误：%s 已存在且不是软链接，请手动处理后重试\n", linkPath)
			os.Exit(1)
		}
	}

	if err := os.Symlink(versionDir, linkPath); err != nil {
		fmt.Printf("创建软链接失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ 已设置全局：%s %s\n", lang, ver)
	fmt.Printf("链接：%s --> %s\n", linkPath, versionDir)
}

func handleList(args []string) {
	nopRoot, err := getNopRoot()
	if err != nil {
		fmt.Printf("获取nop根目录失败：%v\n", err)
		os.Exit(1)
	}
	versionsDir := filepath.Join(nopRoot, "versions")

	_, err = os.Stat(versionsDir)
	if os.IsNotExist(err) {
		fmt.Println("暂无任何已安装版本")
		return
	}

	langEntries, err := os.ReadDir(versionsDir)
	if err != nil {
		fmt.Printf("读取版本目录失败：%v\n", err)
		os.Exit(1)
	}

	for _, langEntry := range langEntries {
		if !langEntry.IsDir() {
			continue
		}
		langName := langEntry.Name()
		fmt.Printf("[%s]\n", langName)

		verDir := filepath.Join(versionsDir, langName)
		verEntries, err := os.ReadDir(verDir)
		if err != nil {
			fmt.Printf("  读取版本失败：%v\n", err)
			continue
		}
		for _, verEntry := range verEntries {
			if verEntry.IsDir() {
				fmt.Printf("  - %s\n", verEntry.Name())
			}
		}
	}
}

func handleRemove(args []string) {
	if len(args) < 3 {
		fmt.Println("用法：nop remove <lang> <version>")
		fmt.Println("示例：nop remove python 3.12.7")
		os.Exit(1)
	}
	lang := args[1]
	ver := args[2]

	nopRoot, err := getNopRoot()
	if err != nil {
		fmt.Printf("获取nop根目录失败：%v\n", err)
		os.Exit(1)
	}
	installDir := filepath.Join(nopRoot, "versions", lang, ver)
	linkPath := filepath.Join(nopRoot, "current", lang)

	if _, err := os.Stat(installDir); os.IsNotExist(err) {
		fmt.Printf("%s %s 不存在\n", lang, ver)
		os.Exit(1)
	}

	if linkInfo, err := os.Lstat(linkPath); err == nil && linkInfo.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(linkPath)
		// 两边都做 EvalSymlinks，避免因 nopRoot 中含符号链接导致字符串比较不等
		resolvedInstall, _ := filepath.EvalSymlinks(installDir)
		if err == nil && resolvedInstall == target {
			fmt.Printf("⚠️  当前全局版本就是 %s %s，删除后全局版本会失效\n", lang, ver)
			reader := bufio.NewReader(os.Stdin)
			fmt.Print("继续删除？(y/n) ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(input)
			if input != "y" {
				fmt.Println("已取消删除")
				os.Exit(0)
			}
		}
	}

	if err := os.RemoveAll(installDir); err != nil {
		fmt.Printf("删除失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ 已删除 %s %s\n", lang, ver)
}

func handleClean(args []string) {
	nopRoot, err := getNopRoot()
	if err != nil {
		fmt.Printf("获取nop根目录失败：%v\n", err)
		os.Exit(1)
	}
	tmpDir := filepath.Join(nopRoot, "tmp")
	if _, err := os.Stat(tmpDir); os.IsNotExist(err) {
		fmt.Println("临时目录不存在，无需清理")
		return
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("⚠️  将清空临时目录：%s\n", tmpDir)
	fmt.Print("确认删除全部临时缓存文件？(y/n) ")
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input != "y" {
		fmt.Println("已取消清理")
		os.Exit(0)
	}

	if err := os.RemoveAll(tmpDir); err != nil {
		fmt.Printf("清理失败：%v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		fmt.Printf("重建临时目录失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ 临时缓存清理完成")
}

func handleShell(args []string) {
	fmt.Println("TODO: shell子命令，v0.2占位")
}

func printHelp() {
	fmt.Println(`nop 版本管理器 v0.2
命令：
  install   安装语言运行时/SDK (node/go:解压官方包; python:本地源码编译)
  deps      安装语言对应的系统依赖（仅python支持）
  global    设置全局版本，创建软链接
  list      列出本地版本
  remove    删除本地版本
  clean     清理下载缓存临时目录
  shell     shell相关功能（待实现）

使用提示：
python安装额外参数：--optimize 开启优化编译
示例：nop install python 3.12.7 --optimize

请把下面这行加入你的 ~/.bashrc 或者 ~/.zshrc（nop 不会自动修改你的 shell 配置）
export PATH="$HOME/.nop/current/node/bin:$HOME/.nop/current/go/bin:$HOME/.nop/current/python/bin:$PATH"
`)
}

func main() {
	if runtime.GOOS != "linux" {
		fmt.Println("nop v0.2 仅支持Linux系统")
		os.Exit(1)
	}

	if len(os.Args) < 2 {
		printHelp()
		os.Exit(0)
	}
	args := os.Args[1:]

	switch args[0] {
	case "install":
		handleInstall(args)
	case "deps":
		handleDeps(args)
	case "global":
		handleGlobal(args)
	case "list":
		handleList(args)
	case "remove":
		handleRemove(args)
	case "clean":
		handleClean(args)
	case "shell":
		handleShell(args)
	default:
		fmt.Printf("未知命令：%s\n", args[0])
		printHelp()
		os.Exit(1)
	}
}