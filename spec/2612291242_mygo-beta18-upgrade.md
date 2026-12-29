# 升级 mygo 到 v1.0.0-beta.18

## 目标

将 `github.com/egoist/mygo` 从 `v1.0.0-beta.17` 升级到 `v1.0.0-beta.18`，连带 `go tool mygo` 一并更新，保持依赖最新。

## 方案要点

- 执行 `go get github.com/egoist/mygo@v1.0.0-beta.18`、`go get -tool github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.18`（如 go.mod 的 tool 指令未同步）、`go mod tidy`。
- 核对 API 兼容性与上游变化：
  - `cmd/mygo/nsis.go` 无变化，安装器关闭应用的两轮检查逻辑与 `close-app.ps1` 行为保持不变。
  - 本版本主要为 UI/响应式图性能（零闭包绑定、O(K) 多脏布局、场景与光栅 diff/patch 优化）、Windows 辅助功能/拖拽光标修复，以及 Restart Manager 关闭时退出支持；未见影响本项目的破坏性 API。
  - `Vibrancy`、`StateKey`、`WindowStateStore`、`SetPath`、`RequestSingleInstanceLock` 等本项目依赖的接口保持不变。
- 通过编译与测试确认无 API 不兼容。

## 完成标准

- `go.mod` 与 `go.sum` 固定到 `v1.0.0-beta.18`。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
