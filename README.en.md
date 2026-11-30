# NOP

**Seek the essential.**

A multi-language runtime version manager.

No hooks. No shims. No pretending. Your system stays untouched.

[中文](README.md) · **English**

---

## What it is

Existing version managers take one of two paths: inject a hook into your shell with `eval "$(xxx init)"`, or drop a layer of shims on disk to intercept commands.

NOP takes a third: **symlinks + subprocess isolation**.

- `nop global` only repoints `~/.nop/current/<lang>` — no shell config is touched
- `nop local` only writes a `.nop.toml` — pure declaration, zero side effects
- `nop exec` assembles PATH inside its own process and hands it to the child; the parent shell is never touched

Supports Node.js / Python / Go / Java / Rust on Linux / macOS / Windows (amd64 · arm64). Single static Go binary, download and run.

GPU stacks such as CUDA / ROCM are out of scope for now — we will revisit them after v1.0.

---

## Install

Linux / macOS, auto-detects amd64 / arm64:

```bash
curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.sh | bash
```

Windows (PowerShell):

```powershell
irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1 -OutFile $env:TEMP\nop.ps1
powershell -ExecutionPolicy Bypass -File $env:TEMP\nop.ps1
```

Installs to `~/.local/bin/nop` (`%LOCALAPPDATA%\nop\nop.exe` on Windows), with an optional user-level PATH entry. System-wide variables are never modified.

No script needed — just take the binary (`nop-<os>-<arch>[.exe]`) and put it on your PATH:

```bash
curl -LO https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/nop-linux-amd64
chmod +x nop-linux-amd64 && sudo mv nop-linux-amd64 /usr/local/bin/nop
```

Uninstall:

```bash
curl -fsSL https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.sh | bash -s uninstall
# or simply: rm -f ~/.local/bin/nop && rm -rf ~/.nop
```

```powershell
& ([scriptblock]::Create((irm https://gitcode.com/Tomzero-git/nop/releases/download/v0.4/install.ps1))) uninstall
```

---

## Usage

```bash
nop install node 22.0.0              # node / python / go / java / rust
nop install node 22                  # fuzzy version: resolves to the latest 22.x patch
nop install java 21 --dist temurin   # skip the prompt and pick the JDK distribution
nop global node 22.0.0               # set the global version: repoints a symlink only
nop list                             # installed versions, tagged (global) / (local)
nop uninstall python 3.11.0          # remove one installed version (alias of nop remove)
nop uninstall node 22                # remove the highest installed 22.x
```

A version can be a bare prefix (`22` / `1.23` / `3.12`):

- `install` queries the upstream index and picks the newest patch release of that major series;
- `global` / `uninstall` only look at what is already installed locally and pick the highest — no network;
- `.nop.toml` and `nop exec` require exact versions — a project config has to be reproducible, not "some 22.x".

Project-level declarations:

```bash
nop local node 22.0.0     # write into .nop.toml, keeping existing comments and content
nop local                 # show what this project declares
nop local node --unset    # drop the declaration for one language
```

```toml
# .nop.toml
node = "22.0.0"
python = "3.12.0"
```

Subdirectories work too: nop walks upward for the nearest `.nop.toml`, the way it would look for `.git`.

Subprocess isolation:

```bash
nop exec npm test       # inject PATH for this one command only
nop exec -- node -v     # explicit separator, so arguments are not parsed by nop
nop exec                # no command: open a subshell with the runtime ready
```

Version precedence: `explicit command line > .nop.toml > global`. If a project pins a version that is not installed, nop fails loudly instead of silently falling back.

Command mode prints no banner, and passes output and exit codes through untouched — safe for CI.

Cache:

```bash
nop cache list            # disk usage per language
nop cache clean node -y   # drop every installed version of node
```

---

## How it works

```text
~/.nop/
├── versions/<lang>/<version>/                    # real installations
├── current/<lang> -> versions/<lang>/<version>   # global symlink (mklink /D on Windows)
├── tmp/                                          # download staging
└── nop.toml                                      # optional global config (e.g. UI language)
```

`nop global` only touches `current/<lang>`. Add `~/.nop/current/<lang>/bin` to your PATH once, and switching versions afterwards never requires editing PATH again.

`nop exec` takes the other road: it prepends the resolved version's bin directory to PATH for the child process, and that's gone when the process exits.

```text
nop exec npm test
   ├─ resolve: .nop.toml (node=22.0.0) > current/node (20.11.0)
   ├─ prepend: ~/.nop/versions/node/22.0.0/bin
   └─ run npm test (exit code passed through)
```

---

## Why not mise / fnm / nvm?

| | mise / fnm / nvm | NOP |
|--|-----------------|-----|
| Shell intrusion | `eval` hook, injected functions | None — no config is modified |
| Version switching | shim interception | Symlink straight to the real binary |
| Project versions | Requires a hook to switch automatically | `.nop.toml` + `nop exec`, explicit by design |
| Configuration | Layered files with complex precedence | One layer of links under `~/.nop/current/` |
| Binary | Rust, large, slow cold start | Single static Go binary, starts instantly |
| Windows | Convoluted shim logic | Directory symlink via `mklink /D` |

---

## Known limitations

- Creating symlinks on Windows requires Administrator or Developer Mode; if you would rather not, use `nop exec`
- On Unix, the first Python install builds from source and needs gcc / clang plus zlib, libssl and friends
- On Windows, Python uses the official CPython standalone builds and needs access to the GitHub API
- `nop exec` isolates versions only — not the working directory or the filesystem

---

## Contributing

- When filing an issue, include your OS, the output of `nop --version`, and steps to reproduce.
- Build instructions and code conventions live in [CONTRIBUTING.en.md](CONTRIBUTING.en.md).
- Please read [CODE_OF_CONDUCT.en.md](CODE_OF_CONDUCT.en.md) first: nvm / fnm / pyenv / uv / mise are all excellent projects. nop simply takes a different architectural path, and has no interest in rivalry.

---

## License

MIT License · © 2026 NOP Contributors

Collects no data · Uninstalling is just `rm -rf ~/.nop`

---

> **NOP — Seek the essential.**
>
> No hooks, no shims, no pretending. Your system stays untouched. Your versions stay managed.
