# Contributing

**English** · [中文](CONTRIBUTING.md)

## Build

Go 1.23+ is required (no third-party dependencies — `go.mod` pulls in nothing but the standard library).

```bash
go build -o nop .
./nop --version        # without ldflags, the version reads "dev"
```

Release builds inject the version number:

```bash
go build -ldflags "-s -w -X main.buildVersion=0.4.0" -o nop .
```

The six release targets:

```bash
for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${t%/*}; arch=${t#*/}
  out=nop-$os-$arch; [ "$os" = windows ] && out=$out.exe
  GOOS=$os GOARCH=$arch go build -ldflags "-s -w -X main.buildVersion=0.4.0" -o "$out" .
done
```

Before committing, make sure these are clean:

```bash
gofmt -l .        # should print nothing
go vet ./...
```

## Code layout

| File | Responsibility |
|------|----------------|
| `main.go` | Argument parsing and command dispatch |
| `core.go` | install / global / list / remove / cache, plus the help text |
| `lang.go` | Per-language and per-JDK-distribution download, extraction, verification, installation |
| `platform.go` | Naming maps for each ecosystem (OS, arch and archive extensions for node / go / rust / adoptium / corretto / zulu / graalvm) |
| `platform_unix.go` / `platform_windows.go` | Platform differences in symlinks and terminal I/O (`os.Symlink` / `mklink /D`) |
| `version_resolve.go` | Fuzzy version resolution (prefix match against installed versions / newest patch release from the upstream index) |
| `project.go` | Reading and writing `.nop.toml`, and locating the project root |
| `exec.go` | Version resolution and PATH injection for `nop exec` |
| `i18n.go` | Chinese/English message tables and language detection |
| `util.go` | Shared helpers: download, hashing, extraction, size calculation |

Business logic must not contain `runtime.GOOS` branches — all platform differences stay inside `platform*.go`.

## Messages and i18n

**Every user-facing string must go through the message table. No hardcoded output.**

```go
say("install_success", lang, ver, dir)    // print one line of ordinary output
text := sayText("total_prefix", n)        // text only, for assembling tables
return errf("err_invalid_version", ver)   // errors: key + args only
```

- All strings live in the `messages` table in `i18n.go`; every key needs both a `zh` and an `en` entry;
- Do not build errors with `fmt.Errorf("some English text…")` — return `errf(key, args...)` and let `main` render it per language via `errText`;
- The placeholder count must match between the Chinese and English templates (`%s` / `%v` in the same positions), otherwise `Sprintf` emits `%!s(MISSING)`;
- `fmt.Sprintf` is still fine for **non-message** work: URLs, paths, filenames;
- Language selection order: `NOP_LANG` > `lang` in `~/.nop/nop.toml` > system locale (`LC_ALL` / `LC_MESSAGES` / `LANG`).

The help text works the same way: `helpLinesZh` and `helpLinesEn` in `core.go` must stay structurally aligned (same line count), so a new command means editing both.

## Filing an issue

Include your OS and architecture, the output of `nop --version`, the steps to reproduce, and the relevant `nop list` output or `.nop.toml` contents. Feature proposals are welcome — just keep the discussion objective and civil.
