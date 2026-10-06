package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"archive/tar"
	"compress/gzip"
)

func hasCommand(name string) bool {
	cmd := exec.Command("command", "-v", name)
	err := cmd.Run()
	return err == nil
}

func getNopRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".nop"), nil
}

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
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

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

	err = os.MkdirAll(targetDir, 0755)
	if err != nil {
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

		fullPath := filepath.Join(targetDir, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(fullPath, 0755)
			if err != nil {
				return err
			}
		case tar.TypeReg:
			outFile, err := os.Create(fullPath)
			if err != nil {
				return err
			}
			_, err = io.Copy(outFile, tarReader)
			outFile.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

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
	err = os.MkdirAll(targetDir, 0755)
	if err != nil {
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
		fullPath := filepath.Join(targetDir, name)

		switch header.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(fullPath, 0755)
			if err != nil {
				return err
			}
		case tar.TypeReg:
			outFile, err := os.Create(fullPath)
			if err != nil {
				return err
			}
			_, err = io.Copy(outFile, tarReader)
			outFile.Close()
			if err != nil {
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
	_, err = io.Copy(h, f)
	if err != nil {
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
		name := parts[1]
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
	if strings.Contains(text, "centos") || strings.Contains(text, "rocky") || strings.Contains(text, "rhel") || strings.Contains(text, "fedora") {
		return "rhel"
	}
	return "unknown"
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
		err = downloadFile(url, tmpTar)
		if err != nil {
			fmt.Printf("下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://nodejs.org/dist/v%s/SHASUMS256.txt", ver)
		resp, err := http.Get(shasumUrl)
		if err != nil {
			fmt.Printf("拉取SHASUMS失败：%v\n", err)
			os.Exit(1)
		}
		shasumBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			fmt.Printf("读取SHASUMS失败：%v\n", err)
			os.Exit(1)
		}
		tarName := fmt.Sprintf("node-v%s-linux-x64.tar.gz", ver)
		expectHash, err := findSha256(string(shasumBody), tarName)
		if err != nil {
			fmt.Printf("查找预期哈希失败：%v\n", err)
			os.Exit(1)
		}
		localHash, err := calcFileSha256(tmpTar)
		if err != nil {
			fmt.Printf("计算本地文件哈希失败：%v\n", err)
			os.Exit(1)
		}
		if localHash != expectHash {
			fmt.Printf("❌ 哈希校验不匹配！预期:%s 本地:%s\n", expectHash, localHash)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("开始解压")
		err = extractTarGz(tmpTar, installDir)
		if err != nil {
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
		url := fmt.Sprintf("https://dl.google.com/go/go%s.linux-amd64.tar.gz", ver)
		tmpTar := filepath.Join(nopRoot, "tmp", fmt.Sprintf("go-%s.tar.gz", ver))
		_ = os.MkdirAll(filepath.Join(nopRoot, "tmp"), 0755)

		fmt.Printf("正在下载：%s\n", url)
		err = downloadFile(url, tmpTar)
		if err != nil {
			fmt.Printf("下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://dl.google.com/go/go%s.sha256", ver)
		resp, err := http.Get(shasumUrl)
		if err != nil {
			fmt.Printf("拉取sha256失败：%v\n", err)
			os.Exit(1)
		}
		shasumBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			fmt.Printf("读取sha256失败：%v\n", err)
			os.Exit(1)
		}
		expectHash := strings.TrimSpace(string(shasumBody))
		localHash, err := calcFileSha256(tmpTar)
		if err != nil {
			fmt.Printf("计算本地文件哈希失败：%v\n", err)
			os.Exit(1)
		}
		if localHash != expectHash {
			fmt.Printf("❌ 哈希校验不匹配！预期:%s 本地:%s\n", expectHash, localHash)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("开始解压SDK")
		err = extractGoSDK(tmpTar, installDir)
		if err != nil {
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
		err = downloadFile(url, tmpTar)
		if err != nil {
			fmt.Printf("源码下载失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("源码下载完成，正在校验sha256哈希")
		shasumUrl := fmt.Sprintf("https://www.python.org/ftp/python/%s/SHA256SUMS", ver)
		resp, err := http.Get(shasumUrl)
		if err != nil {
			fmt.Printf("拉取SHA256SUMS失败：%v\n", err)
			os.Exit(1)
		}
		shasumBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			fmt.Printf("读取SHA256SUMS失败：%v\n", err)
			os.Exit(1)
		}
		tarName := fmt.Sprintf("Python-%s.tgz", ver)
		expectHash, err := findSha256(string(shasumBody), tarName)
		if err != nil {
			fmt.Printf("查找预期哈希失败：%v\n", err)
			os.Exit(1)
		}
		localHash, err := calcFileSha256(tmpTar)
		if err != nil {
			fmt.Printf("计算本地文件哈希失败：%v\n", err)
			os.Exit(1)
		}
		if localHash != expectHash {
			fmt.Printf("❌ 哈希校验不匹配！预期:%s 本地:%s\n", expectHash, localHash)
			os.Exit(1)
		}
		fmt.Println("✅ sha256校验通过")

		fmt.Println("源码解压开始")
		err = extractTarGz(tmpTar, installDir)
		if err != nil {
			fmt.Printf("源码解压失败：%v\n", err)
			os.Exit(1)
		}
		os.Remove(tmpTar)

		srcDir := filepath.Join(installDir, fmt.Sprintf("Python-%s", ver))
		fmt.Printf("准备进入源码目录：%s\n", srcDir)

		fmt.Println("正在执行 ./configure")
		var confArgs []string
		confArgs = append(confArgs, "--prefix", installDir)
		if optimize {
			fmt.Println("🔔 开启优化编译 --enable-optimizations（编译耗时会大幅增加）")
			confArgs = append(confArgs, "--enable-optimizations")
		}
		cmdConf := exec.Command("./configure", confArgs...)
		cmdConf.Dir = srcDir
		cmdConf.Stdout = os.Stdout
		cmdConf.Stderr = os.Stderr
		err = cmdConf.Run()
		if err != nil {
			fmt.Printf("configure 失败: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("正在执行 make")
		cmdMake := exec.Command("make")
		cmdMake.Dir = srcDir
		cmdMake.Stdout = os.Stdout
		cmdMake.Stderr = os.Stderr
		err = cmdMake.Run()
		if err != nil {
			fmt.Printf("make 失败: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("正在执行 make install")
		cmdInstall := exec.Command("make", "install")
		cmdInstall.Dir = srcDir
		cmdInstall.Stdout = os.Stdout
		cmdInstall.Stderr = os.Stderr
		err = cmdInstall.Run()
		if err != nil {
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
		var cmd *exec.Command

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
		err := cmd.Run()
		if err != nil {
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

	if fi, err := os.Lstat(linkPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			err = os.Remove(linkPath)
			if err != nil {
				fmt.Printf("删除旧软链接失败：%v\n", err)
				os.Exit(1)
			}
		}
	}

	err = os.Symlink(versionDir, linkPath)
	if err != nil {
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
		if err == nil {
			if target == installDir {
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
	}

	err = os.RemoveAll(installDir)
	if err != nil {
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

	err = os.RemoveAll(tmpDir)
	if err != nil {
		fmt.Printf("清理失败：%v\n", err)
		os.Exit(1)
	}
	err = os.MkdirAll(tmpDir, 0755)
	if err != nil {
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

请把下面这行加入你的 ~/.bashrc 或者 ~/.zshrc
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
