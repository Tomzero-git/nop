# NOP

**探索本真之境**

多语言运行时版本管理器。

不 hook · 不 shim · 不伪装。你的系统，我不碰。

**中文** · [English](README.en.md)

---

## 它是什么

现有版本管理器有两条路：往 shell 里 `eval "$(xxx init)"` 注入 hook，或者往磁盘里塞一层 shim 垫片拦截命令。

NOP 走第三条：**软链接 + 子进程隔离**。

- `nop global` 只改 `~/.nop/current/<lang>` 这一层链接，不碰任何 shell 配置
- `nop local` 只写一个 `.nop.toml`，纯声明，无副作用
- `nop exec` 在自己的进程里拼好 PATH 再交给子进程，父 shell 一个字节都没被碰过

支持 Node.js / Python / Go / Java / Rust，Linux / macOS / Windows（amd64 · arm64），Go 单静态二进制，下载即用。

CUDA / ROCM 这类 GPU 计算栈暂不在范围内，v1.0 之后再考虑。

---

## 安装

Linux / macOS，自动识别 amd64 / arm64：

```bash
curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.sh | bash
```

Windows（PowerShell）：

```powershell
irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1 -OutFile $env:TEMP\nop.ps1
powershell -ExecutionPolicy Bypass -File $env:TEMP\nop.ps1
```

装到 `~/.local/bin/nop`（Windows 为 `%LOCALAPPDATA%\nop\nop.exe`），可选加入用户级 PATH，不碰系统变量。

不想用脚本，就直接拿二进制（`nop-<os>-<arch>[.exe]`）丢进 PATH：

```bash
curl -LO https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/nop-linux-amd64
chmod +x nop-linux-amd64 && sudo mv nop-linux-amd64 /usr/local/bin/nop
```

卸载：

```bash
curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.sh | bash -s uninstall
# 或者：rm -f ~/.local/bin/nop && rm -rf ~/.nop
```

```powershell
& ([scriptblock]::Create((irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1))) uninstall
```

---

## 用法

```bash
nop install node 22.0.0              # node / python / go / java / rust
nop install node 22                  # 模糊版本：解析到 22 的最新补丁版
nop install java 21 --dist temurin   # 跳过交互直接指定 JDK 发行版
nop global node 22.0.0               # 设全局版本：只建链接，不改 shell
nop list                             # 已安装版本，标注 (global) / (local)
nop uninstall python 3.11.0          # 删除某个已装版本，等同于 nop remove
nop uninstall node 22                # 删掉 22 下最高的已装版本
```

版本号可以只写前缀（`22` / `1.23` / `3.12`）：

- `install` 会查该语言官方索引，取这个主版本下最新的补丁版再装；
- `global` / `uninstall` 只看本地已装版本，挑其中最高的，不联网；
- `.nop.toml` 与 `nop exec` 要求完整版本号 —— 项目配置必须能复现，不能留在“22 之类的”悬念上。

项目级声明：

```bash
nop local node 22.0.0     # 写入 .nop.toml，保留文件里已有的注释与内容
nop local                 # 查看当前项目的声明
nop local node --unset    # 移除该语言的声明
```

```toml
# .nop.toml
node = "22.0.0"
python = "3.12.0"
```

在子目录里也能命中：nop 像找 `.git` 一样逐级向上查找最近的 `.nop.toml`。

子进程隔离：

```bash
nop exec npm test       # 只给这一条命令注入 PATH
nop exec -- node -v     # 显式分隔，避免参数被 nop 解析
nop exec                # 不带命令：开一个带好运行时的子 shell
```

版本优先级：`命令行显式指定 > .nop.toml > 全局版本`。项目锁定的版本没装会直接报错，不会静默降级。
命令模式不打印任何横幅，输出与退出码原样透传，CI 里可以放心用。

缓存：

```bash
nop cache list            # 各语言磁盘占用
nop cache clean node -y   # 清空 node 的所有版本
```

---

## 工作原理

```text
~/.nop/
├── versions/<lang>/<version>/                    # 真实安装目录
├── current/<lang> -> versions/<lang>/<version>   # 全局链接（Windows 为 mklink /D）
├── tmp/                                          # 下载暂存
└── nop.toml                                      # 可选全局配置（如界面语言）
```

`nop global` 只动 `current/<lang>`。把 `~/.nop/current/<lang>/bin` 加进 PATH 一次，之后切版本只改链接，PATH 不用再动。

`nop exec` 是另一条路：把命中版本的可执行目录临时前置到 PATH，随进程退出即消失。

```text
nop exec npm test
   ├─ 解析：.nop.toml(node=22.0.0) > current/node(20.11.0)
   ├─ 前置：~/.nop/versions/node/22.0.0/bin
   └─ 执行 npm test（退出码原样带回）
```

---

## 为什么不用 mise / fnm / nvm？

| | mise / fnm / nvm | NOP |
|--|-----------------|-----|
| shell 侵入 | `eval` hook，注入函数 | 零侵入，不改任何配置 |
| 版本切换 | shim 垫片拦截 | 软链接，直指真实二进制 |
| 项目级版本 | 要 hook 才能自动切换 | `.nop.toml` + `nop exec`，显式生效 |
| 配置 | 多层文件，优先级复杂 | `~/.nop/current/` 一层链接 |
| 二进制 | Rust，体积大，冷启动慢 | Go 单静态二进制，秒启 |
| Windows | shim 逻辑复杂 | 目录符号链接 `mklink /D` |

---

## 已知限制

- Windows 建符号链接需要管理员权限或「开发者模式」；不想动链接可以只用 `nop exec`
- Unix 上 Python 首次安装走源码编译，依赖 gcc / clang、zlib、libssl 等工具链
- Windows 上 Python 使用 CPython 官方独立发行包，需要能访问 GitHub API
- `nop exec` 只隔离版本，不隔离工作目录与文件系统

---

## 参与

- 提 issue 请带上操作系统、`nop --version` 输出和复现步骤。
- 构建方式与代码约定见 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 交流前请读一下 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)：nvm / fnm / pyenv / uv / mise 都是很优秀的项目，nop 只是换了一套底层架构，无意对立。

---

## 许可证

MIT License · © 2026 NOP Contributors

不收集任何数据 · 卸载只需 `rm -rf ~/.nop`

---

> **NOP — 探索本真之境**
>
> 不 hook，不 shim，不伪装。你的系统，我不碰。你的版本，我管好。
