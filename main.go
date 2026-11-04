package main

/*
main.go —— 入口层
职责：
1. 接收 go build -ldflags 注入的版本与编译目标平台（源码内不硬编码版本号）
2. 命令行参数解析
3. 把解析结果分发给 core.go / lang.go 的命令实现
构建示例：
go build -ldflags "-s -w -X main.buildVersion=0.3.0 \
-X main.buildOS=linux -X main.buildArch=amd64" -o nop .
*/

import (
	"fmt"
	"os"
	"strings"
)

// 命令名常量，消除魔法字符串，统一复用
const (
	cmdNameVersion = "version"
	cmdNameHelp    = "help"
	cmdNameInstall = "install"
	cmdNameGlobal  = "global"
	cmdNameList    = "list"
	cmdNameRemove  = "remove"
	cmdNameUninst  = "uninstall"
	cmdNameCache   = "cache"
	cmdNameLocal   = "local"
	cmdNameExec    = "exec"
	cacheSubClean  = "clean"
	cacheSubList   = "list"
)

// 由构建脚本通过 -ldflags -X 注入；未注入时走兜底值，源码内不硬编码版本号。
var (
	buildVersion string
)

// command 是解析后的命令意图
type command struct {
	name     string // install / global / list / remove / cache / local / exec / help / version
	lang     string
	version  string
	dist     string   // --dist，仅 java 使用
	sub      string   // cache 子命令：clean / list
	yes      bool     // -y / --yes
	unset    bool     // local --unset
	execArgs []string // exec 透传的命令与参数
}

func main() {
	lang = detectLang()
	args := os.Args[1:]
	if len(args) == 0 {
		printHelp()
		return
	}
	cmd, err := parseArgs(args)
	if err != nil {
		fmt.Fprint(os.Stderr, sayText("err_prefix", errText(err)))
		fmt.Fprint(os.Stderr, sayText("err_help_hint"))
		os.Exit(1)
	}
	switch cmd.name {
	case cmdNameVersion:
		printVersion()
		return
	case cmdNameHelp:
		printHelp()
		return
	}
	if err := dispatch(cmd); err != nil {
		fmt.Fprint(os.Stderr, "\n"+sayText("err_prefix", errText(err)))
		os.Exit(1)
	}
}

// dispatch 分发解析完成的 command 到对应业务实现
func dispatch(c command) error {
	switch c.name {
	case cmdNameInstall:
		return cmdInstall(c.lang, c.version, c.dist)
	case cmdNameGlobal:
		return cmdGlobal(c.lang, c.version)
	case cmdNameList:
		return cmdList(c.lang)
	case cmdNameRemove, cmdNameUninst:
		return cmdRemove(c.lang, c.version)
	case cmdNameCache:
		switch c.sub {
		case cacheSubList:
			return cmdCacheList()
		case cacheSubClean:
			return cmdCacheClean(c.lang, c.yes)
		default:
			return errf("err_unknown_cache", c.sub)
		}
	case cmdNameLocal:
		return cmdLocal(c.lang, c.version, c.unset)
	case cmdNameExec:
		return cmdExec(c.execArgs)
	}
	return errf("err_unknown_cmd", c.name)
}

// parseArgs 把命令行参数解析成 command。
// 这里只做语法层解析，业务校验交给 core.go / lang.go。
func parseArgs(args []string) (command, error) {
	c := command{}
	firstArg := args[0]
	switch firstArg {
	case "-v", "--version", cmdNameVersion:
		c.name = cmdNameVersion
		return c, nil
	case "help", "-h", "--help":
		c.name = cmdNameHelp
		return c, nil
	case cmdNameInstall:
		c.name = cmdNameInstall
		var pos []string
		rest := args[1:]
		for i := 0; i < len(rest); i++ {
			arg := rest[i]
			switch {
			case arg == "--dist":
				if i+1 >= len(rest) {
					return c, errf("err_dist_needs_value")
				}
				c.dist = rest[i+1]
				i++
			case strings.HasPrefix(arg, "--dist="):
				c.dist = strings.TrimPrefix(arg, "--dist=")
			case strings.HasPrefix(arg, "-"):
				return c, errf("err_unknown_flag", arg)
			default:
				pos = append(pos, arg)
			}
		}
		if len(pos) < 2 {
			return c, errf("err_usage_install")
		}
		if len(pos) > 2 {
			return c, errf("err_too_many_args", strings.Join(pos[2:], " "))
		}
		c.lang, c.version = pos[0], pos[1]
		return c, nil
	case cmdNameGlobal, cmdNameRemove, cmdNameUninst:
		c.name = firstArg
		if len(args) < 3 {
			return c, errf("err_usage_global_remove", firstArg)
		}
		if len(args) > 3 {
			return c, errf("err_too_many_args", strings.Join(args[3:], " "))
		}
		c.lang, c.version = args[1], args[2]
		return c, nil
	case cmdNameList:
		c.name = cmdNameList
		if len(args) > 2 {
			return c, errf("err_too_many_args", strings.Join(args[2:], " "))
		}
		if len(args) == 2 {
			c.lang = args[1]
		}
		return c, nil
	case cmdNameCache:
		c.name = cmdNameCache
		var pos []string
		for _, a := range args[1:] {
			if a == "-y" || a == "--yes" {
				c.yes = true
				continue
			}
			if strings.HasPrefix(a, "-") {
				return c, errf("err_unknown_flag", a)
			}
			pos = append(pos, a)
		}
		if len(pos) == 0 {
			return c, errf("err_usage_cache")
		}
		c.sub = pos[0]
		if c.sub != cacheSubClean && c.sub != cacheSubList {
			return c, errf("err_unknown_cache", c.sub)
		}
		if len(pos) > 2 {
			return c, errf("err_too_many_args", strings.Join(pos[2:], " "))
		}
		if len(pos) == 2 {
			c.lang = pos[1]
		}
		return c, nil
	case cmdNameLocal:
		c.name = cmdNameLocal
		var pos []string
		for _, a := range args[1:] {
			switch {
			case a == "--unset" || a == "-u":
				c.unset = true
			case a == "-h" || a == "--help":
				c.name = cmdNameHelp
				return c, nil
			case strings.HasPrefix(a, "-"):
				return c, errf("err_unknown_flag", a)
			default:
				pos = append(pos, a)
			}
		}
		if len(pos) > 2 {
			return c, errf("err_too_many_args", strings.Join(pos[2:], " "))
		}
		if len(pos) >= 1 {
			c.lang = pos[0]
		}
		if len(pos) == 2 {
			c.version = pos[1]
		}
		if c.unset && c.lang == "" {
			return c, errf("err_usage_local_unset")
		}
		if c.unset && c.version != "" {
			return c, errf("err_local_unset_conflict")
		}
		return c, nil
	case cmdNameExec:
		c.name = cmdNameExec
		rest := args[1:]
		// 支持 nop exec -- <command>，避免命令自身的 flag 被误解析
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
		// 仅当 -h / --help 是唯一参数时显示帮助；其余一律原样透传给子进程
		if len(rest) == 1 && (rest[0] == "-h" || rest[0] == "--help") {
			c.name = cmdNameHelp
			return c, nil
		}
		c.execArgs = rest
		return c, nil
	}
	return c, errf("err_unknown_cmd", firstArg)
}
