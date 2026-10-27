# NOP

**探索本真之境**

多语言运行时与 GPU 计算栈的统一版本管理器。

不 hook · 不 shim · 不伪装。你的系统，我不碰。

---

## 哲学

现有的版本管理器有两种思路：

1. **往你的 shell 里塞东西** —— `eval "$(xxx init)"`、hook、函数注入、PATH 劫持
2. **往你的磁盘里塞垫片** —— shim 目录、几十个符号链接做命令拦截

NOP 选了第三条路：**软链接 + 子进程隔离**（v0.3 已实现软链接全局切换，`nop exec` 子进程隔离为保留命令，v0.4 完成）。

`nop global` 只创建 `~/.nop/current/<lang>` 的符号链接，不修改任何 shell 配置。你的 shell 干干净净，版本切换靠链接指向。

> 你的系统本来就该是干净的。NOP 不往里塞任何多余的东西。

---

## 核心特性

- 🛡 **零注入** — 不往 shell 注入任何函数，不需要 `eval "$(nop init)"`
- 🔗 **纯软链接切换** — 版本切换靠符号链接，不用 shim 垫片拦截
- ⚡ **子进程隔离** — `nop exec` 在子进程中设环境，父 shell 不受影响（v0.4 完成）
- 📦 **单静态二进制** — Go 编译，无运行时依赖，下载即可用
- 🖥 **跨平台** — Linux / macOS（amd64 + arm64），Windows v0.4 设计确认 `mklink /d`
- 🤖 **AI 企业友好** — CI 环境、容器、WDAC 策略下均可运行

---

## 当前状态（v0.3）

| 平台 | 状态 |
|------|------|
| Linux (amd64/arm64) | ✅ 可用 |
| macOS (amd64/arm64) | ✅ 可用 |
| Windows | 🚧 v0.4（设计已确认 `mklink /d`） |

| 功能 | 状态 |
|------|------|
| `nop install` — 下载并安装运行时 | ✅ 已实现 |
| `nop global` — 软链接切换全局版本 | ✅ 已实现 |
| `nop list` — 列出已安装版本 | ✅ 已实现 |
| `nop remove` — 删除指定版本 | ✅ 已实现 |
| `nop cache` — 缓存管理（clean/list） | ✅ 已实现 |
| `nop local` — 项目级版本声明 | 🚧 保留命令，v0.4 |
| `nop exec` — 子进程级版本隔离执行 | 🚧 保留命令，v0.4 |
| 兼容 `.nvmrc` / `.python-version` 等 | 🚧 v0.4 |
| CUDA / ROCM 管理 | 🚧 v0.5 |
| TUI 选择器 | 🚧 v0.6 |

---

## 支持的运行时

| 类别 | 支持项 | 状态 |
|------|--------|------|
| 语言 | Node.js · Python · Go · Java · Rust | ✅ v0.3 已实现 |
| GPU 栈 | CUDA · ROCM | 🚧 v0.5 规划 |
| 兼容文件 | `.nvmrc` · `.node-version` · `.python-version` · `.go-version` · `.java-version` · `.rust-toolchain` | 🚧 v0.4 规划 |

版本优先级：`命令行显式指定 > .nop.toml > 单文件 > 全局版本`

---

## 快速开始

### 安装（推荐：install.sh 自动检测系统）

bash

Linux / macOS — 自动检测架构（amd64 / arm64）并安装

curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.3/install.sh | bash

验证

nop --version

输出：nop v0.3.0 linux amd64

或 nop v0.3.0 darwin arm64（Apple Silicon Mac）


脚本会自动完成：
- 检测操作系统（Linux / macOS）和架构（amd64 / arm64）
- 下载对应二进制到 `~/.local/bin/nop`
- 询问是否将 `~/.local/bin` 加入 PATH

### 手动安装（不使用 install.sh）

bash

Linux amd64

curl -LO https://gitcode.com/Tomzero-git/nop/releases/download/v0.3/nop-linux-amd64

chmod +x nop-linux-amd64

sudo mv nop-linux-amd64 /usr/local/bin/nop

macOS Apple Silicon (arm64)

curl -LO https://gitcode.com/Tomzero-git/nop/releases/download/v0.3/nop-darwin-arm64

chmod +x nop-darwin-arm64

sudo mv nop-darwin-arm64 /usr/local/bin/nop


### 卸载

bash

使用 install.sh 卸载（交互式确认）

curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.3/install.sh | bash -s uninstall

或手动卸载

rm -f ~/.local/bin/nop

rm -rf ~/.nop


> Windows 用户请等待 v0.4。设计已确认使用 `mklink /d`（目录软链接），不碰 junction。

---

### 用法

bash

安装指定版本

nop install node 22.0.0

nop install python 3.12.0

nop install java 21 --dist temurin

nop install go 1.23.6

nop install rust 1.82.0

设置全局版本（创建软链接，不修改 shell 配置）

nop global node 22.0.0

列出已安装版本

nop list

nop list node

删除指定版本

nop remove python 3.11.0

缓存管理

nop cache list              # 查看各语言磁盘占用

nop cache clean node -y     # 清空 node 所有缓存版本

nop cache clean -y          # 清空全部缓存


### 工作原理（v0.3）

text

~/.nop/

├── versions/<lang>/<version>/   # 实际安装目录

├── current/<lang> -> versions/<lang>/<version>  # 全局软链接

├── tmp/                         # 下载暂存


`nop global` 只操作 `current/<lang>` 符号链接。你需要手动将 `~/.nop/current/<lang>/bin` 加入 PATH（一次性操作），之后切换版本只需 `nop global`，PATH 不用再动。

### 与 shell 的关系

**NOP 不修改任何 shell 配置。** 不会往 `.bashrc`、`.zshrc`、PowerShell Profile 里写任何东西。没有 `eval "$(nop init)"`，没有 hook，没有 shim。

如需在终端直接使用运行时，手动将以下路径加入 PATH（以 Node.js 为例）：

bash

export PATH=" HOME/.nop/current/node/bin: PATH"


---

## 为什么不用 mise / fnm / nvm？

| | mise / fnm / nvm | NOP |
|--|-----------------|-----|
| shell 侵入 | `eval` hook，注入函数 | **零侵入，不修改任何配置** |
| 版本切换 | shim 垫片拦截 | **软链接，直接指向真实二进制** |
| 配置 | 多层文件，优先级复杂 | **`~/.nop/current/` 一层链接** |
| 二进制 | Rust，体积大，冷启动慢 | **Go 单静态二进制，秒启** |
| CUDA / ROCM | 不支持 | **v0.5 规划** |
| Windows | shim 逻辑复杂 | **v0.4 设计确认 mklink /d** |

---

## 开发计划

> 当前版本：v0.3（核心架构已验证）

### 已实现

- [x] `nop install` — Node.js / Python / Go / Java / Rust
- [x] `nop global` — 软链接切换全局版本
- [x] `nop list` / `nop remove` / `nop cache`
- [x] Linux & macOS (amd64/arm64)
- [x] 零注入、纯软链接切换
- [x] `install.sh` — 自动检测 OS/架构 + uninstall 支持

### v0.4 — 打穿核心体验

- [ ] `nop local` — 项目级版本声明（写入 `.nop.toml`）
- [ ] `nop exec` — 子进程级版本隔离执行
- [ ] 兼容单文件：`.nvmrc` / `.python-version` 等
- [ ] Windows 支持：`mklink /d` 实现
- [ ] `install.ps1 uninstall` 完善 Windows 支持

### v0.5 — CUDA / ROCM 管理

- [ ] CUDA 版本管理（Linux 优先，含驱动兼容性检测）
- [ ] ROCM 版本管理
- [ ] AI 企业场景：CI / 容器 / WDAC 策略

### v0.6 — 百宝箱

- [ ] `nop ci` — CI 环境版本切换
- [ ] 数据库版本管理
- [ ] TUI 选择器（bubbletea）

### 已知限制

- Windows：创建全局软链接需要管理员权限（v0.4 解决）
- Python 源码编译依赖系统编译工具链（gcc/clang, zlib, libssl 等）
- `nop exec` 子进程隔离在 v0.3 为保留命令，v0.4 实现

### 全程原则

**无 shim、不注入 shell 钩子，仅安装阶段可选一次性添加 PATH。**

---

## 社区行为指引

欢迎参与 nop 项目交流！为维护友好的开源讨论氛围，请遵守下面的约定。

### 交流原则

1. **尊重所有开源项目与维护者。** nvm、fnm、pyenv、uv、mise 等都是非常优秀的工具，为开发者社区做出了巨大贡献。nop 的设计灵感来源于这些成熟项目，只是选择了一套不同的底层架构，不存在否定、替代或者推翻其他项目的目的。
2. **友好讨论技术，理性对比不同方案的优缺点。** 欢迎讨论 nop 的优势与缺陷，但请勿恶意贬低、嘲讽其他开源项目。
3. **技术观点可以不同，交流态度保持友善。** 对于引战、踩一捧一的言论，维护者会进行提醒。

### 维护者备用回复

> 感谢你对 nop 的喜爱。nop 的设计灵感，来源于这些成熟的上游工具。它们本身十分优秀，只是我个人不太喜欢 shim 这套架构，因此重新实现了一套不同的方案，并且整合它们的优点。
> 请不要恶意贬低这些成熟项目，贬低上游工具，同样是对 nop 和整个开源社区的不尊重。

### 持续对立抬杠备用回复

> 不同版本管理器只是设计取舍不同，各有适用场景。nop 只是多一个选择，无意和其他项目对立，我们希望友好交流。

### 如何有效提问题

- 提交 issue 尽量带上操作系统、nop 版本、复现步骤。
- 功能建议欢迎讨论，但请保持客观理性。

---

## 许可证

MIT License · © 2026 NOP Contributors

不收集任何数据 · 卸载只需 `rm -rf ~/.nop`

---

> **NOP — 探索本真之境**
>
> 不 hook，不 shim，不伪装。你的系统，我不碰。你的版本，我管好。