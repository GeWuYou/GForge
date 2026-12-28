# GForge

[English README](README.md)

**AI 原生离线游戏资产生产引擎、六大实验室本地 Studio 工作台、CLI 与 MCP Server。**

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
gforge doctor
gforge daemon status
gforge studio --workspace /path/to/your-game
```

更多关于 `systemd --user` 托管、Studio 一键自更新、Shell 补全（`gforge completion bash|zsh|fish|powershell`）与版本回退说明，请参阅 [docs/self-update.md](docs/self-update.md)。

## 一键接入 AI Agent（MCP 配置 + 独立 Skills）

一条命令即可为常用 AI 编程客户端写入 `gforge` MCP 配置：

```sh
gforge mcp install-config --client claude       # Claude Code / Claude Desktop
gforge mcp install-config --client cursor       # Cursor
gforge mcp install-config --client antigravity  # Antigravity
gforge mcp install-config --client codex        # Codex CLI
```

GForge 在 `skills/` 目录下内置 6 份零项目耦合的独立 Agent 技能说明，外部 AI Agent 可按需加载：

| 实验室 / 领域 | CLI 命令面 | MCP 工具前缀 | Studio 路由 | Agent Skill |
| :--- | :--- | :--- | :--- | :--- |
| **色板实验室（Palette Lab）** | `gforge palette ...` | `gf_*_palette*` | `/w/<slug>/palette` | [gforge-palette](skills/gforge-palette/SKILL.md) |
| **UI 框体实验室（UI Chrome Lab）** | `gforge ui ...` | `gf_ui_*` | `/w/<slug>/ui-chrome` | [gforge-ui-chrome](skills/gforge-ui-chrome/SKILL.md) |
| **精灵沙盒（Sprite Sandbox）** | `gforge sprite ...` | `gf_sprite_*` | `/w/<slug>/sprites` | [gforge-sprite](skills/gforge-sprite/SKILL.md) |
| **音频实验室（Audio Lab）** | `gforge audio ...` | `gf_audio_*` | `/w/<slug>/audio` | [gforge-audio](skills/gforge-audio/SKILL.md) |
| **动态立绘实验室（Portrait Rig Lab）** | `gforge portrait ...` | `gf_portrait_*` | `/w/<slug>/portraits` | [gforge-portrait](skills/gforge-portrait/SKILL.md) |
| **媒体与特效 QA（Media & VFX QA）** | `gforge vfx ...` / `gforge trailer ...` | `gf_mediaqa_*` | `/w/<slug>/media-qa` | [gforge-media-qa](skills/gforge-media-qa/SKILL.md) |

## 六大实验室与核心能力

- **四合一静态单二进制（`gforge`）**：
  - **CLI**：`gforge <domain> <action> --json`（英文优先、确定性退出码、Shell 补全、24 小时更新提示）
  - **MCP Server**：`gforge mcp`（stdio）、`gforge mcp install-config` 与 `POST /mcp`（Streamable HTTP，JSON-RPC 2.0 `2025-06-18`），与 HTTP API / CLI 保持 100% 能力对等
  - **本地常驻 Studio 守护进程**：`gforge daemon install-service` / `gforge studio`（仅监听 `127.0.0.1:4173`，纯 Go SQLite 持久化、120ms 合并 SSE、混合 `fsnotify` + WSL2 轮询监听）
  - **外部插件协议**：自动发现 `gforge-<name>` 外部插件（兼容 Python/ML 与第三方 CLI 工具）
- **六大集成式资产生产实验室**：
  1. **色板实验室（`gforge palette`）**：参考截图 OKLCH 聚类提取、3/5/7/9 阶 Hue-Shifted 材质色阶合成、定量门禁 `PAL001–PAL004`（前景背景 ΔL、APCA/WCAG、Brettel 三类色盲分离度、彩度与面积预算）及 3D LUT / 色阶 PNG / Godot `.tres` / Aseprite `.gpl` / GFramework YAML 导出。
  2. **UI 框体实验室（`gforge ui`）**：4× 超采样确定性 9-slice 程序化烘焙（可直接联动色板 7 阶色阶）、Lanczos-3 降采样、`UIB001–UIB005` 边框/对称/闭合/边距门禁（支持工作区规格与独立 PNG/目录审计）以及 Godot `.png.import` + `StyleBoxTexture`/`Theme` `.tres` 导出。
  3. **精灵沙盒（`gforge sprite`）**：绿/品红抠像、去溢色、Alpha Bleed、黑白双底精确抠像（Double-Background Matting）、波谷切帧、行拼接与镜像翻转、逐帧偏移微调、声明式 JSON 配方与 `S1–S5` 图层完整性 + 双足行走步态审计。
  4. **音频实验室（`gforge audio`）**：纯 Go 程序化合成（PolyBLEP、FM、Modal、Noise、Karplus-Strong Pluck）+ CC0 采样分层、无缝循环拼接、声学 QA 门禁（DC 偏移、峰值上限、分类 RMS 响度带、循环接缝、VFX 节拍对齐）及 16-bit PCM WAV + `audio_manifest.json` 确定性导出。
  5. **动态立绘实验室（`gforge portrait`）**：零 SDK 二维分层网格动态立绘绑定验证（`portrait_rig.json`），覆盖硬门禁 `A/B/C/F/U/S6`（网格翻转与拉伸、无缝循环、眨眼锁定、胸腔呼吸隔离、遮挡留边预算、配饰宿主一致性）与建议门禁 `G`。
  6. **媒体与特效 QA（`gforge vfx`、`gforge trailer`）**：VFX 样本工艺门禁（`VFX001–VFX005` + Golden SHA-256）与预告片成片/原始录制 QA（`TRL001–TRL005`、聊天分享 20 MB 自动上限、响度检测、Lanczos 缩略图接触表生成）。
- **统一评审收件箱（Review Inbox）与环境诊断（Doctor）**：
  - **可点击 Agent 交付链接 & 评审收件箱（`/w/<slug>/reviews`）**：`gforge delivery create` 生成直达工作台深链（`http://127.0.0.1:4173/w/<slug>/<lab>/<id>`），人类评审批注可通过 `gforge review list`（`gf_list_reviews`）跨领域回读给 Agent。
  - **环境诊断（`/doctor`）**：`gforge doctor` 一键探测外部媒体工具（如 `ffmpeg`/`ffprobe`）、守护进程状态、已注册工作区与外部插件。
- **现代工作台体验**：中英双语界面、浅色/深色主题 × 4 套强调色预设（钴蓝/绯樱/星紫/翠绿）、无闪烁主题 Favicon、`⌘K` 快捷命令面板、实时 SSE 状态徽章与内置发行说明的一键校验自更新弹窗。

## 从源码构建（贡献者）

```sh
just setup
just install-git-hooks light
just generate-api
just check
just install
```

完整文档索引见 [docs/README.md](docs/README.md)，系统架构与跨领域资产图谱见 [docs/architecture.md](docs/architecture.md)。

## 开源协议

Apache-2.0
