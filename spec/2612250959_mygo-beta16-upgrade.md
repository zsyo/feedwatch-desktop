# 升级 mygo 到 v1.0.0-beta.16

## 目标

升级 `github.com/egoist/mygo` 到 `v1.0.0-beta.16`，引入上游对 Windows NSIS 安装器取消弹窗的修复（#4475、#4469）与安装器弹窗本地化，并核对其他可引入的优化。

## 方案要点

- `go get github.com/egoist/mygo@v1.0.0-beta.16` 并 `go mod tidy`。
- 核对 beta.16 的破坏性 API（`NumberInput` / `DecimalInput` 返回 `*NumberInputElement`，`SplitElement.Label` 返回 `*SplitElement`）是否命中本项目；beta.16 未改变 NSIS 的 `CloseMainWindow()` 关闭机制，因此 `internal/app/installer*.go` 与 `main.go` 中用于托盘隐藏时主动退出、保留确认弹窗、避免多安装器误判的三阶段巡检仍需保留。
- 核对 beta.16 新增能力与本项目的匹配度：`NotificationOptions.Actions`、`Tray.OnMenuWillOpen`、文件拖放等本项目未使用，不强行引入；直接受益于安装器弹窗本地化、UI/渲染稳定性修复和主线程 Signal 访问检查。
- 构建 Windows 安装包验证中文语言包与安装器脚本生成正常。

## 完成标准

- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...`、`go tool mygo i18n check` 与 Windows 安装包构建通过，改动本地提交。
