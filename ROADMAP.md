# FoxPlay 路线图

## 已发布（1.0.x）
- Windows 10/11 x64 桌面端（便携包、安装包）
- Linux amd64/arm64 桌面端（tar.gz、deb、rpm）
- Docker：客厅伴侣 + Web 版多架构镜像（GHCR）
- 品牌、文案、标识、插件接口与环境变量全面自有化；去除遥测依赖与上游外部指向

## 进行中 / 下一步
- [ ] Android TV / 手机 APK：包名已迁移为 `com.foxnangang.foxplay.tv`，待 CI 出包与签名（标准 + API22 兼容包）
- [ ] iOS 客户端：工程已迁移为 `FoxPlay`，待 macOS 构建未签名 IPA
- [ ] macOS 桌面端：交叉可构建未签名 `.app`，正式签名 / DMG 需 macOS 与开发者证书
- [ ] 自建插件仓库 `foxnangang/foxplay-plugins`（远程插件市场）
- [ ] 自有更新签名密钥与更新源（`mygo keygen` + 自有发布 Pages/R2）
- [ ] 文档站与下载页

## 长期
- 功能跟随上游社区修复与平台适配，按 FoxPlay 自有版本节奏发布
