# ADM-Go

ADM 桌面端的 Wails v3 实现。目标是与现有 Tauri 版 ADM **页面、交互、配置与数据契约 1:1 对齐**，并继续复用同一套 `admAgent` 服务端与本地模型运行时。

## 下载

安装包与更新见 [GitHub Releases](https://github.com/autoDeploymentModel/adm-go/releases)。

## 当前状态

已进入实现阶段（M0–M2 基础链路可运行）：

- Wails v3.1.0 桌面壳 + 原生前端镜像 + Tauri 兼容 shim；
- 设置、模型列表、云端模型、技能商店、Agent 视图（sidecar / SSE / workspace）可用；
- 本地 `llama-server` 启动/停止、`admAgent` sidecar、项目记忆、附件、日志、llama.cpp 安装已接入；
- Docker 模型、微信 iLink、应用自升级、模型崩溃自动重启仍为占位/待移植。

完整方案、契约与验收清单见：

- [`docs/DEVELOPMENT_PLAN.md`](docs/DEVELOPMENT_PLAN.md)

## 开发

```bash
# 准备 admAgent sidecar（取 ../admAgent 编译产物 / ../src-tauri/binaries / ../adm-binaries 中最新的一份）
node scripts/prepare-agent-binary.mjs

# 同步 ../src、生成 bindings、构建
wails3 build

# 打包 Windows NSIS 安装包 → bin/ADM-Go-amd64-installer.exe（user 级安装；需已安装 NSIS）
wails3 task windows:package INSTALL_SCOPE=user

# 运行
./bin/ADM-Go.exe
```

常用环境变量：

- `ADM_GO_DATA_DIR`：数据根目录（Windows 默认 exe 目录；exe 目录不可写时回退 `%LOCALAPPDATA%\ADM-Go`）
- `ADM_GO_MODELS_DIR` / `ADM_GO_LLAMACPP_DIR`：复用已有模型 / llama.cpp
- `ADM_GO_DEBUG=1`：打开 WebView2 调试端口 9222 与 debug 日志

## 版本号

只修改根目录 [`version.go`](version.go) 的 `Version`，它是唯一版本来源。本地 `wails3 build` / `wails3 task build` 会先执行 `scripts/sync-version.mjs`，自动同步到 `build/config.yml`、macOS `Info.plist`、Windows `info.json` 和 Linux `nfpm.yaml`。CI 只在推送 `v*` tag 时触发，同样从 `version.go` 读版本；tag 与 `version.go` 不一致会直接报错。

## 上游

- 参考实现（只读）：`../src`、`../src-tauri`、`../admAgent`
- 架构/契约文档：`../doc/`
- `frontend/dist/` 为生成目录，禁止手改；ADM-Go 专属前端文件放在 `web/`。
