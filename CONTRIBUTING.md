# 参与 FoxPlay

感谢反馈与贡献！提 issue / PR 前请先看以下约定：

## 提 Issue
- 先搜索已有 issue；一个 issue 只写一个问题或建议。
- 请写明：FoxPlay 版本（设置 → 关于与更新）、系统版本、显卡型号、复现步骤与报错原文。
- 播放类问题请附日志片段（数据目录 `logs/app.log`）。

## 提 PR
- 先对齐再写代码：修 bug 可直接提；新功能 / UI 改动请先开 issue 讨论。
- 一个 PR 只做一件事，不要夹带无关重构或格式化。
- 提交前本地跑 `go test -short ./...` 与 `gofmt`。
- 改动插件接口时同步更新 `sdk/` 并运行 `go test ./internal/plugin -run TestPluginSDKArtifactsInSync -update-sdk`。
- 不要提交密钥、keystore、token 或构建产物。

## 开发环境
见 README「开发与构建」；Go 1.27+，桌面端可用 `go tool mygo build`，Android / iOS 需要额外工具链（见 `scripts/` 与 `guides/`）。
