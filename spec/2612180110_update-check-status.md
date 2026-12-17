# 检查更新状态与发布页跳转

## 目标

修复检查更新只显示远端版本号的问题：明确区分「发现更新」「已是最新版」「暂无可用版本」，发现更新时提供跳转到对应 GitHub Release 的按钮。

## 方案

- `internal/domain` 增加结构化更新结果，包含状态、远端版本号和 Release 页面地址。
- `internal/app/update.go` 接收当前版本号，使用 `golang.org/x/mod/semver` 比较当前版本与远端 tag；无法解析当前版本时按发现更新处理。
- `internal/app/update.go` 保留发布范围过滤，并把匹配 Release 的 `html_url` 一并返回。
- `internal/ui/about.go` 根据结构化结果显示状态和按钮；`internal/ui/window.go` 的 `Controller` 接口同步更新。
- `internal/app/update_test.go` 覆盖版本比较与结果状态；README 不改动。

## 完成标准

- 本地 `0.1.1`、远端 `v0.2.0` 显示「发现更新：v0.2.0」，并出现可跳转到对应 Release 的按钮。
- 当前版本不低于匹配 Release 时显示「已是最新版」，不显示跳转按钮。
- 格式检查、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全部通过。
- 本地提交，不执行远端操作。
