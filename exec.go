package main

/*
exec.go —— 子进程级版本隔离（nop exec）
职责：在不改动父 shell 的前提下，为一条命令或一个子 shell 临时注入 PATH。
  1. 版本解析：.nop.toml（就近项目根） > 全局版本（nop global）
  2. PATH 注入：把命中版本的可执行目录前置到 PATH，只影响本进程及其子进程
  3. 无参数时拉起交互子 shell；有参数时直接执行命令并透传退出码

设计要点：
  · nop 自己的进程环境改完就退出，父 shell 一个字节都没被碰过
  · 命令模式不打印任何横幅，避免污染管道输出（CI 里 `nop exec npm test` 必须干净）
*/
import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// activeRuntime 描述一条已解析并注入的运行时
type activeRuntime struct {
	lang   string
	ver    string
	source string // local / global
	binDir string
}

func cmdExec(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	// 1. 解析项目声明与全局版本
	projFile, hasProj := findProjectFile(cwd)
	projVers := map[string]string{}
	if hasProj {
		projVers = readProjectVersions(projFile)
	}

	locals, globals, err := collectActiveRuntimes(projVers)
	if err != nil {
		return err
	}
	if len(locals)+len(globals) == 0 {
		return errf("err_exec_no_runtime")
	}

	// 2. 注入 PATH：项目声明的版本优先，其次全局版本，最后才是系统原有 PATH
	all := append(append([]activeRuntime{}, locals...), globals...)
	dirs := make([]string, 0, len(all))
	for _, r := range all {
		dirs = append(dirs, r.binDir)
	}
	newPath := strings.Join(dirs, string(os.PathListSeparator))
	if old := os.Getenv("PATH"); old != "" {
		newPath += string(os.PathListSeparator) + old
	}
	// 改写自身进程环境：既让下面的 exec.Command 能按新 PATH 找到命令，
	// 也保证子进程完整继承。父 shell 不在这个进程里，天然不受影响。
	if err := os.Setenv("PATH", newPath); err != nil {
		return errf("err_exec_setpath", err)
	}
	if hasProj {
		_ = os.Setenv("NOP_PROJECT_ROOT", filepath.Dir(projFile))
	}
	_ = os.Setenv("NOP_ACTIVE", activeSummary(all))

	// 3a. 无参数：开子 shell
	if len(args) == 0 {
		shell, shellArgs := defaultShell()
		printExecBanner(projFile, hasProj, all, shell)
		return runAndPropagate(shell, shellArgs)
	}

	// 3b. 有参数：直接执行，输出与退出码原样透传
	return runAndPropagate(args[0], args[1:])
}

// collectActiveRuntimes 按语言解析版本，分成「项目声明」与「全局回退」两组。
// 项目里声明了但没装的版本直接报错：项目锁定的版本缺失是硬错误，不能静默降级成全局版本。
func collectActiveRuntimes(projVers map[string]string) (locals, globals []activeRuntime, err error) {
	for _, l := range supportedLangs {
		ver, source, ok := resolveVersion(projVers, l)
		if !ok {
			continue
		}
		dir, err := versionDir(l, ver)
		if err != nil {
			return nil, nil, err
		}
		bin, found := locateRuntime(l, dir)
		if !found {
			if source == "local" {
				return nil, nil, errf("err_exec_pinned_missing", l, ver, l, ver)
			}
			continue
		}
		r := activeRuntime{lang: l, ver: ver, source: source, binDir: filepath.Dir(bin)}
		if source == "local" {
			locals = append(locals, r)
		} else {
			globals = append(globals, r)
		}
	}
	return locals, globals, nil
}

// activeSummary 生成 NOP_ACTIVE 的值，例如 node=22.0.0 python=3.12.0
func activeSummary(list []activeRuntime) string {
	parts := make([]string, 0, len(list))
	for _, r := range list {
		parts = append(parts, r.lang+"="+r.ver)
	}
	return strings.Join(parts, " ")
}

func printExecBanner(projFile string, hasProj bool, all []activeRuntime, shell string) {
	if hasProj {
		say("exec_project", projFile)
	}
	say("exec_banner")
	for _, r := range all {
		tag := sayText("exec_source_global")
		if r.source == "local" {
			tag = sayText("exec_source_local")
		}
		say("exec_line", padRight(r.lang, 8), padRight(r.ver, 12), tag)
	}
	say("exec_shell", shell)
}

// runAndPropagate 执行命令并透传退出码。
// 退出码必须原样带回，否则 `nop exec npm test` 在 CI 里永远是绿的。
func runAndPropagate(name string, args []string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		os.Exit(exitErr.ExitCode())
	}

	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return errf("err_exec_notfound", name)
	}
	return errf("err_exec_run", name, err)
}
