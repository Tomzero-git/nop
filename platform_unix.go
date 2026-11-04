//go:build !windows

package main

/*
platform_unix.go —— Linux / macOS 的链接与终端交互
职责：
  1. 全局版本切换：原生符号链接（os.Symlink）
  2. 交互终端：/dev/tty（curl|bash 管道安装时 stdin 被占，必须走 tty）
*/
import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ============================================================
// 1. 全局版本切换：原生软链接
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
		return errf("err_not_symlink", linkPath)
	}
	return os.Remove(linkPath)
}

// linkTarget 读取符号链接指向路径（统一返回绝对路径）。
// 这里刻意不用 filepath.EvalSymlinks：目标被删除后它直接报错，
// 而「链接指向哪个版本」正是失效提示最需要的信息。
func linkTarget(linkPath string) (string, error) {
	target, err := os.Readlink(linkPath)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(linkPath), target)
	}
	return filepath.Clean(target), nil
}

// ============================================================
// 2. 交互式终端检测与输入
// ============================================================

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

// ============================================================
// 3. 子 shell 选择（nop exec 无参数时）
// ============================================================

// defaultShell 返回用户登录 shell：NOP_SHELL 显式指定 > $SHELL > /bin/sh
func defaultShell() (string, []string) {
	if sh := strings.TrimSpace(os.Getenv("NOP_SHELL")); sh != "" {
		return sh, nil
	}
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		if fi, err := os.Stat(sh); err == nil && !fi.IsDir() {
			return sh, nil
		}
	}
	return "/bin/sh", nil
}
