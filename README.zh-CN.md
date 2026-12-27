# GForge

[English README](README.md)

**AI 原生离线游戏创作工具链、本地 Studio 工作台、CLI 与 MCP Server。**

单静态二进制分发（`CGO_ENABLED=0`，Go 1.26 + `//go:embed` React 19 SPA），面向人机共驾的游戏资产管线，与具体游戏引擎零运行时耦合。

## 一键安装（官方校验发行版）

### Linux / macOS / WSL2

```sh
# 下载官方校验发行版至 ~/.local/bin/gforge，并在 Linux 上自动启用 systemd --user 后台服务
curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.ps1 | iex
```

验证安装并打开本地 Studio：

```sh
gforge version
gforge daemon status
gforge studio --workspace /path/to/your-game
```

更多关于 `systemd --user` 托管、Studio 一键自更新、Shell 补全（`gforge completion bash|zsh|fish|powershell`）与版本回退说明，请参阅 [docs/self-update.md](docs/self-update.md)。

## 核心能力

- **四合一静态单二进制（`gforge`）**：
  - **CLI**：`gforge <domain> <action> --json`（英文优先、确定性退出码、Shell 补全、24 小时更新提示）
  - **MCP Server**：`gforge mcp`（stdio）与 `POST /mcp`（Streamable HTTP，JSON-RPC 2.0 `2025-06-18`），与 HTTP API / CLI 保持 100% 能力对等
  - **本地常驻 Studio 守护进程**：`gforge daemon install-service` / `gforge studio`（仅监听 `127.0.0.1:4173`，纯 Go SQLite 持久化、120ms 合并 SSE、混合 `fsnotify` + WSL2 轮询监听）
  - **外部插件协议**：自动发现 `gforge-<name>` 外部插件（兼容 Python/ML 与第三方 CLI 工具）
- **可点击 Agent 交付链接**：`gforge delivery create` 生成直达工作台链接（`http://127.0.0.1:4173/w/<slug>/palette/<id>`），Agent 交付后人类点开即可实时预览、微调并回写结构化评审反馈。
- **色板实验室（`gforge palette`）**：
  - 参考截图 OKLCH 聚类提取（确定性 K-Means++、亮度档位分析、语义锚点建议）
  - 3/5/7/9 阶 Hue-Shifted 材质色阶合成
  - 定量门禁 `PAL001–PAL004`（前景背景 ΔL、APCA/WCAG 文本对比度、Brettel 1997 三类色盲分离度、彩度与面积预算）
  - 确定性资产导出：`32×32×32` Godot 4 3D LUT PNG、色阶图集 PNG、Godot `.tres`、Aseprite `.gpl`、GFramework YAML 与 SHA-256 溯源记录
- **现代工作台体验**：中英双语界面、浅色/深色主题 × 4 套强调色预设（钴蓝/绯樱/星紫/翠绿）、无闪烁主题 Favicon、`⌘K` 快捷命令面板、实时 SSE 状态徽章、内置发行说明与自动重启重连的一键自更新弹窗。

## 从源码构建（贡献者）

```sh
just setup
just install-git-hooks light
just generate-api
just check
just install
```

完整文档索引见 [docs/README.md](docs/README.md)。

## 开源协议

Apache-2.0
