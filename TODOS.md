# nop 开发计划（TODO）
> v0.1：核心基础框架（当前目标）
仅管理本机已手动放置的 Node / Python 版本；
不包含自动下载、源码编译功能。

v0.1 子命令：
- list
- global
- local
- shell
- run
- pip
- npm

目录约定：`~/.nop/versions/`
版本优先级：`NOP_SHELL_ENV` > .nop-version > ~/.nop/global

## 后续迭代计划
### v0.2
1. `nop install` 子命令
   - Node：下载官方预编译包，直接解压
   - Python：源码现场编译
2. 生态兼容：读取项目目录 `.nvmrc`（仅只读，不修改文件）
3. 新增支持读取 `.python-version`（pyenv兼容）

### v0.3+
1. Windows平台适配（重点处理符号链接管理员权限提示）
2. 更多校验、错误提示优化
3. 可选：缓存版本索引，加快list查询

## 已知待处理平台备注
- Windows：创建全局软链接，需要管理员权限；文档标注为已知限制
- 全程原则：**无shim、不注入shell钩子，仅安装阶段可选一次性添加PATH**
