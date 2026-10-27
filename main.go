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
	cmdNameCache   = "cache"
	cacheSubClean  = "clean"
	cacheSubList   = "list"
)

// 由构建脚本通过 -ldflags -X 注入；未注入时走兜底值，源码内不硬编码版本号。
var (
	buildVersion string
	buildOS      string
	buildArch    string
)

// command 是解析后的命令意图
type command struct {
	name    string // install / global / list / remove / cache / help / version
	lang    string
	version string
	dist    string // --dist，仅 java 使用
	sub     string // cache 子命令：clean / list
	yes     bool   // -y / --yes
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printHelp()
		return
	}
	cmd, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		fmt.Fprintln(os.Stderr, "执行 nop help 查看用法")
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
		fmt.Fprintf(os.Stderr, "\n❌ %v\n", err)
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
	case cmdNameRemove:
		return cmdRemove(c.lang, c.version)
	case cmdNameCache:
		switch c.sub {
		case cacheSubList:
			return cmdCacheList()
		case cacheSubClean:
			return cmdCacheClean(c.lang, c.yes)
		default:
			return fmt.Errorf("未知 cache 子命令：%s", c.sub)
		}
	}
	return fmt.Errorf("未知命令：%s", c.name)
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
					return c, fmt.Errorf("--dist 需要提供参数值")
				}
				c.dist = rest[i+1]
				i++
			case strings.HasPrefix(arg, "--dist="):
				c.dist = strings.TrimPrefix(arg, "--dist=")
			case strings.HasPrefix(arg, "-"):
				return c, fmt.Errorf("未知参数：%s", arg)
			default:
				pos = append(pos, arg)
			}
		}
		if len(pos) < 2 {
			return c, fmt.Errorf("用法：nop install <lang> <version> [--dist <发行版>]")
		}
		if len(pos) > 2 {
			return c, fmt.Errorf("参数过多：%s", strings.Join(pos[2:], " "))
		}
		c.lang, c.version = pos[0], pos[1]
		return c, nil
	case cmdNameGlobal, cmdNameRemove:
		c.name = firstArg
		if len(args) < 3 {
			return c, fmt.Errorf("用法：nop %s <lang> <version>", firstArg)
		}
		if len(args) > 3 {
			return c, fmt.Errorf("参数过多：%s", strings.Join(args[3:], " "))
		}
		c.lang, c.version = args[1], args[2]
		return c, nil
	case cmdNameList:
		c.name = cmdNameList
		if len(args) > 2 {
			return c, fmt.Errorf("参数过多：%s", strings.Join(args[2:], " "))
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
				return c, fmt.Errorf("未知参数：%s", a)
			}
			pos = append(pos, a)
		}
		if len(pos) == 0 {
			return c, fmt.Errorf("用法：nop cache <clean|list> [lang] [-y]")
		}
		c.sub = pos[0]
		if c.sub != cacheSubClean && c.sub != cacheSubList {
			return c, fmt.Errorf("未知 cache 子命令：%s（可选：clean / list）", c.sub)
		}
		if len(pos) > 2 {
			return c, fmt.Errorf("参数过多：%s", strings.Join(pos[2:], " "))
		}
		if len(pos) == 2 {
			c.lang = pos[1]
		}
		return c, nil
	}
	return c, fmt.Errorf("未知命令：%s", firstArg)
}
