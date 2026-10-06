# nop
nop 是一个使用 Go 开发的轻量版本管理器，用于管理 Node 和 Python。

> ⚠️ **公告**
> nop 目前为全新开发工具，处于早期版本，存在潜在不稳定性。后续版本会持续新增功能，并逐步提升稳定性，欢迎测试反馈问题。

## 核心设计思路
nop 使用软链接实现版本切换，**不使用 shim 垫片，不注入 shell 钩子**。
仅在安装阶段，可选择一次性把 nop 加入 PATH，目的是让系统找到 nop 这个命令。
系统原生的 node / python 命令不会被 nop 干预。
需要调用指定版本解释器时，使用 `nop run`、`nop pip`、`nop npm`。

适合人群：
需要在 systemd、cron、ssh 无交互环境运行脚本，不喜欢 shim 架构带来的环境问题的开发者。

## v0.2 支持命令
- `nop list`：列出本地已安装版本，展示当前生效版本
- `nop global <node|python> <version>`：设置全局默认版本
- `nop local <node|python> <version>`：在当前目录创建项目本地版本
- `nop shell <node|python> <version>`：输出环境变量，用于临时会话
- `nop run <command> [args...]`：使用选中版本执行命令
- `nop pip [pip args...]`：调用当前选中 Python 的 pip
- `nop npm [npm args...]`：调用当前选中 Node 的 npm
- `nop install <lang> <version> [--optimize]`：安装指定语言版本
  > python 可附加 `--optimize`，开启PGO优化编译，编译耗时更长
- `nop deps python`：一键安装Python源码编译所需系统依赖
- `nop remove <lang> <version>`：删除本地已安装版本
- `nop clean`：清理下载缓存临时目录

## 版本解析优先级（由高到低）
1. 环境变量 `NOP_SHELL_ENV`
2. 当前目录 `.nop-version`
3. 全局软链接 `~/.nop/global`

## 安装
目前仅支持 Linux x86_64。

你可以下载二进制包，或者使用安装脚本进行部署：
curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.2/install.sh | bash