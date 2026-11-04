//go:build windows

package main

/*
platform_windows.go —— Windows 的链接与终端交互
职责：
  1. 全局版本切换：mklink /D（目录符号链接）
     不用 junction，是因为 junction 只支持本机绝对路径、且无法跨卷搬迁；
     mklink /D 与 Unix 软链接语义一致，EvalSymlinks 也能正常解析。
     注意：创建符号链接需要管理员权限或开启「开发者模式」。
  2. 交互终端：CONIN$ / CONOUT$（Windows 没有 /dev/tty）
*/
import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ============================================================
// 1. 全局版本切换：mklink /D
// ============================================================

// createVersionLink 调用系统 mklink 创建目录符号链接 linkPath → target
func createVersionLink(target, linkPath string) error {
	if err := os.MkdirAll(filepath.Dir(linkPath), 0755); err != nil {
		return err
	}
	// 已存在同名链接先摘掉；同名实体目录由调用方（cmdGlobal）拦下，不会走到这里
	if isLink(linkPath) {
		_ = os.Remove(linkPath)
	}

	out, err := exec.Command("cmd", "/c", "mklink", "/D", linkPath, target).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errf("err_link_privilege", err, msg)
		}
		return errf("err_link_create", err)
	}
	return nil
}

// isLink 判断是否符号链接（含 junction）
func isLink(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return true
	}
	// 某些 Windows 版本对 reparse point 只暴露 ModeIrregular，用 Readlink 兜底判定
	_, err = os.Readlink(path)
	return err == nil
}

// removeVersionLink 仅删除链接本身，不触碰目标目录。
// Windows 上 os.Remove 对目录符号链接只删链接、不递归删目标。
func removeVersionLink(linkPath string) error {
	if !isLink(linkPath) {
		return errf("err_not_symlink", linkPath)
	}
	return os.Remove(linkPath)
}

// linkTarget 读取链接指向路径（统一返回绝对路径）。
// Windows 相对链接的 Readlink 结果是相对链接文件所在目录的，需要手工拼接。
func linkTarget(linkPath string) (string, error) {
	target, err := os.Readlink(linkPath)
	if err != nil {
		// junction 等情况退回 EvalSymlinks
		return filepath.EvalSymlinks(linkPath)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(linkPath), target)
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		return resolved, nil
	}
	return filepath.Clean(target), nil
}

// ============================================================
// 2. 交互式终端检测与输入
// ============================================================

func openTTY() (*os.File, error) {
	return os.OpenFile("CONIN$", os.O_RDWR, 0)
}

// readTTYLine 从控制台读取一行，git-bash / CI 等无控制台环境会返回错误
func readTTYLine(prompt string) (string, error) {
	f, err := openTTY()
	if err != nil {
		return "", err
	}
	defer f.Close()
	fmt.Print(prompt)
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// ============================================================
// 3. 子 shell 选择（nop exec 无参数时）
// ============================================================

// defaultShell 返回系统默认命令行解释器：
// NOP_SHELL 显式指定 > %COMSPEC%（默认 cmd.exe）。
// 想用 PowerShell：nop exec 前设置 NOP_SHELL=pwsh。
func defaultShell() (string, []string) {
	if sh := strings.TrimSpace(os.Getenv("NOP_SHELL")); sh != "" {
		return sh, nil
	}
	if sh := strings.TrimSpace(os.Getenv("COMSPEC")); sh != "" {
		return sh, nil
	}
	return "cmd.exe", nil
}
