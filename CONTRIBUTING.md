# 参与开发

**中文** · [English](CONTRIBUTING.en.md)

## 构建

需要 Go 1.23+（无第三方依赖，`go.mod` 只有标准库），与 `go.mod` 里声明的版本保持一致。

```bash
go build -o nop .
./nop --version        # 不加 ldflags 时版本显示为 dev
```

正式产物会注入版本号：

```bash
go build -ldflags "-s -w -X main.buildVersion=0.4.0" -o nop .
```

六个发布目标：

```bash
for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${t%/*}; arch=${t#*/}
  out=nop-$os-$arch; [ "$os" = windows ] && out=$out.exe
  GOOS=$os GOARCH=$arch go build -ldflags "-s -w -X main.buildVersion=0.4.0" -o "$out" .
done
```

提交前请保证：

```bash
gofmt -l .        # 应无输出
go vet ./...
```

## 代码结构

| 文件 | 职责 |
|------|------|
| `main.go` | 参数解析与命令分发 |
| `core.go` | install / global / list / remove / cache 的实现、帮助文本 |
| `lang.go` | 各语言与 JDK 发行版的下载、解压、校验、安装 |
| `platform.go` | 各生态的命名映射（node / go / rust / adoptium / corretto / zulu / graalvm 的 OS、架构、扩展名） |
| `platform_unix.go` / `platform_windows.go` | 符号链接与终端交互的平台差异（`os.Symlink` / `mklink /D`） |
| `version_resolve.go` | 模糊版本号解析（本地已装版本前缀匹配 / 官方索引查最新补丁版） |
| `project.go` | `.nop.toml` 读写与项目根查找 |
| `exec.go` | `nop exec` 的版本解析与 PATH 注入 |
| `i18n.go` | 中英文消息表与语言探测 |
| `util.go` | 下载、哈希、解压、尺寸计算等通用工具 |

业务逻辑里不要出现 `runtime.GOOS` 分支，平台差异一律收在 `platform*.go`。

## 文案与国际化

**所有面向用户的输出都必须走消息表，不写硬编码字符串。**

```go
say("install_success", lang, ver, dir)    // 打印一行普通输出
text := sayText("total_prefix", n)        // 只取文本，用于拼表格
return errf("err_invalid_version", ver)   // 错误：只带 key + 参数
```

- 文案统一放在 `i18n.go` 的 `messages` 表，每个 key 必须有 `zh` 和 `en` 两条；
- 错误不要用 `fmt.Errorf("中文…")` 拼接 —— 返回 `errf(key, args...)`，由 `main` 打印时再按语言渲染（`errText`）；
- 中英文模板的占位符个数必须一致（`%s` / `%v` 对齐），否则 `Sprintf` 会输出 `%!s(MISSING)`；
- `fmt.Sprintf` 仍可正常用于拼 URL、路径、文件名等**非文案**场景；
- 语言选择顺序：`NOP_LANG` > `~/.nop/nop.toml` 的 `lang` > 系统 locale（`LC_ALL` / `LC_MESSAGES` / `LANG`）。

帮助文本同理：`core.go` 里 `helpLinesZh` / `helpLinesEn` 两份必须结构对齐（行数一致），新增命令要同时改两份。

## 提交 issue

带上操作系统与架构、`nop --version` 输出、复现步骤，以及相关的 `nop list` / `.nop.toml` 内容。功能建议欢迎讨论，保持客观理性即可。
