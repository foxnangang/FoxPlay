<div align="center">

<img src="resources/icon.png" width="112" alt="FoxPlay 图标">

# FoxPlay

**开源、原生、多端的视频 · 直播 · 短剧 · 小说客户端（Windows / Linux / Docker；Android TV & iOS 源码就绪，待发版）**

[![Release](https://img.shields.io/github/v/release/foxnangang/FoxPlay?style=flat-square)](https://github.com/foxnangang/FoxPlay/releases/latest)
[![License](https://img.shields.io/badge/License-Apache%202.0-2563eb?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27%20%2B%20MyGo-00add8?style=flat-square)](https://go.dev)

[官网](https://foxplay.foxnan.com) · [下载 Releases](https://github.com/foxnangang/FoxPlay/releases/latest) · [更新日志](CHANGELOG.md) · [路线图](ROADMAP.md) · [参与贡献](CONTRIBUTING.md) · [许可证](LICENSE) · [署名与第三方声明](NOTICE)

</div>

> [!IMPORTANT]
> FoxPlay 是个人独立开源项目，与抖音、红果短剧、番茄小说、TikTok、字节跳动、哔哩哔哩、YouTube / Google、人人视频、虎牙、斗鱼、喜马拉雅等平台均无任何官方关联。请仅使用个人账号并遵守各平台条款；本项目不绕过付费鉴权，自定义插件与订阅源请自行确认合法性。

## 界面预览

<div align="center">
  <img src="docs/screenshots/hero.webp" alt="FoxPlay 桌面端主界面：引力场推荐流（浅色主题）" width="100%">
</div>


## FoxPlay 是什么

FoxPlay 是一个原生桌面客户端：用 Go 与 MyGo 编译为单一可执行文件，不依赖 Electron / 安卓模拟器 / Node / ffmpeg。

- **十种内容模式**：抖音、红果短剧、TikTok、哔哩哔哩、YouTube、人人视频、FoxTV（TVBox 影视）、番茄小说、聚合直播、喜马拉雅；插件体系可继续扩展。
- **原生性能**：视频走系统硬件解码；内置弹幕、评论、字幕、倍速、小窗、分屏、隐身模式、观看历史、下载与本地收藏。
- **多端形态**：Windows / Linux 桌面端；Docker 版「客厅伴侣」（为 Android TV 提供同步与 TVBox T3 引擎）与 Docker Web 版（浏览器直接看片）；Android TV / 手机与 iOS 客户端源码已在本仓库完成迁移，后续版本发版。
- **匿名使用统计**：仅上报随机安装 ID、事件名与非识别性字段（版本/平台/架构/语言、功能开关与使用频次）；不采集账号、观看或搜索内容、IP 原文、设备号；原始事件保留 180 天后自动删除。观看记录、登录态只保存在本机（或你自建的 WebDAV）。详见「隐私与联网」。

## 下载与安装

当前已发布版本见 [Releases](https://github.com/foxnangang/FoxPlay/releases/latest)（版本规则：FoxPlay 自有版本线，`vX.Y.Z`）。

### Windows 10 / 11（x64）
| 文件 | 说明 |
|---|---|
| `FoxPlay-<版本>-windows-amd64-portable.zip` | **推荐**：解压后双击 `FoxPlay.exe`；配置、缓存、日志都在同目录 `data\` |
| `FoxPlay-<版本>-windows-amd64.exe` | 单文件；在同目录放一个空文件 `portable.flag` 即为便携模式 |
| `foxplay-setup-<版本>-amd64.exe` | 标准安装包 |

### Linux（amd64 / arm64）
| 文件 | 说明 |
|---|---|
| `foxplay-<版本>-linux-<arch>.tar.gz` | 便携包：解压后运行 `./foxplay`，或执行 `install.sh` 安装到用户目录 |
| `foxplay_<版本>_<arch>.deb` | Debian / Ubuntu |
| `foxplay-<版本>-1.<arch>.rpm` | Fedora / RHEL |

系统托盘等功能依赖 `libayatana-appindicator3`；Wayland 下部分窗口行为需 X11/XWayland。

### Docker（配对伴侣 + Web 版）
镜像由 GitHub Actions 自动构建（`linux/amd64`、`linux/arm64`）：

```bash
# 客厅伴侣：给 Android TV 提供同步、TVBox T3 引擎（端口 43219/43220/43221）
docker compose up -d

# 浏览器 Web 版（端口 8080，必须设置强口令）
FOXPLAY_WEB_PASSWORD='换成你的强口令' docker compose -f docker-compose.web.yml up -d
```

- 镜像：`ghcr.io/foxnangang/foxplay-companion:<版本>`、`ghcr.io/foxnangang/foxplay-web:<版本>`（也提供 `:latest`）
- 环境变量统一使用 `FOXPLAY_*` 前缀；更多说明见 `deploy/README.md`、`deploy/web.md`

## 开发与构建

需要 **Go 1.27+**（`go.mod` 中有 `tool github.com/egoist/mygo/cmd/mygo`）与系统自带 C/JS 工具链按需。

```bash
# 测试
go test -short ./...

# 构建 Windows（GUI 子系统，带品牌图标与版本信息）
go tool mygo build -platform windows/amd64 -skip-installer -o dist

# 构建 Linux（生成可执行文件、tar.gz、deb、rpm、PKGBUILD）
go tool mygo build -platform linux/amd64 -o dist

# 仅开发调试（不带内嵌图标/更新信息）
go build -ldflags "-H=windowsgui" -o FoxPlay.exe .
```

- 应用配置在 `mygo.json`：`name`、`identifier`（`com.foxnangang.foxplay`）、`version`、`updates`（更新源目前为占位地址，发布签名密钥需自行用 `mygo keygen` 生成后配置）。
- 便携模式：可执行文件同目录存在 `portable.flag` 时，所有数据写入同目录 `data\`（配置 / 缓存 / 日志 / WebView2）。
- 版本号四处同步：`mygo.json`、`mobile-version.txt`、`ios/project.yml`、`ios/FoxPlay.xcodeproj/project.pbxproj`。

### 目录结构
| 路径 | 内容 |
|---|---|
| `internal/` | Go 核心：桌面 UI（`app`）、抖音（`dy`）、红果（`hg`）、B 站（`bili`）、直播（`live`）、YouTube（`yt`）、插件运行时（`plugin`）、网络与镜像（`netproxy`）、Web 客户端（`webclient`）、伴侣服务（`companiond`）、iOS 核心（`core`）等 |
| `cmd/` | 入口：`foxplay-web`、`foxplay-companion`、`tvcore`、`ioscore` 及诊断工具 |
| `tv/android/` | Android TV / 手机客户端（Kotlin + Compose，包名 `com.foxnangang.foxplay.tv`） |
| `ios/` | iOS 客户端（Swift，工程 `FoxPlay`） |
| `resources/` | 品牌图标与模式图标（`icon.svg` 为源文件） |
| `sdk/` | 插件 SDK 类型、清单 Schema（模块名 `foxplay:kit/*`） |
| `deploy/`、`docker-compose*.yml`、`Dockerfile*` | 伴侣 / Web 部署与镜像 |
| `scripts/` | 构建、发布、图标生成脚本 |
| `docs/`、`guides/` | 文档站静态资源与使用/开发指南 |

## 插件

- 内置插件随安装包分发，开箱可用；源码见 `internal/plugin/builtin/`。
- 远程插件市场默认地址为 `foxnangang/foxplay-plugins` 仓库（已上线：`index.json` + 15 个内置插件 `.mdp` 包；也可在设置中自定义订阅源）。
- 插件接口模块名 `foxplay:kit/*`，SDK 见 `sdk/` 与 `guides/dev/`。

## 隐私与联网

- **匿名使用统计**：客户端向自建端点 `https://stats.foxplay.foxnan.com/v1/events` 批量上报匿名事件——随机安装 ID（可重置）、会话 ID、应用版本/平台/架构/系统大版本/语言/渠道，以及事件名与少量非敏感属性（模式名、插件 ID、功能用量）。**不采集**账号/手机号/邮箱、Cookie 或登录态、观看/搜索/收藏内容、IP 原文（服务端与反代均不记录访问日志）、MAC/IMEI/Android ID/IDFA、GPS/精确位置、文件路径、崩溃日志；无第三方统计/广告/崩溃上报 SDK；原始事件保留 180 天，聚合结果长期保留。日志与崩溃记录只写本地 `logs/`。
- **访问网络仅用于功能本身**：所启用平台的内容/登录接口、登录页自带的风控组件、用户主动配置的 WebDAV 同步与 AI 字幕/TTS 服务、系统组件（WebView2、HEVC 扩展）。
- **更新与远端配置**：当前自动更新未签名（不启用）；`mygo.json` 中的更新地址、红果播放配置、插件市场等指向占位/待建设地址，可自行部署替换。

## 许可与署名

- 本项目以 [Apache License 2.0](LICENSE) 开源。
- FoxPlay 为独立品牌分支；上游开源项目及第三方组件的版权、许可与声明完整保留在 [`NOTICE`](NOTICE)、[`LICENSE`](LICENSE) 及各源文件版权头中。
- 商标与合规提醒：「Fox」在部分类别存在第三方商标，如需公开商用或上架应用商店请先自行做商标检索与法律评估。
