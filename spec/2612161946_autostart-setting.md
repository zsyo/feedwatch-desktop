# 设置中心增加开机自启开关

## 目标

- 在设置中心「偏好设置」卡片中增加「开机自启」开关。
- 开启后通过系统登录项/启动项在登录时自动启动 FeedWatch；关闭后移除启动项。
- 开关状态与实际系统状态保持一致，设置失败时恢复开关并提示错误。

## 方案要点

- `ui.Controller` 新增 `OpenAtLogin() bool` 与 `SetOpenAtLogin(bool) error`。
- `internal/app/login.go` 中 `App` 通过 mygo 的 `App.OpenAtLogin()` / `App.SetOpenAtLogin()` 实现，由系统保存登录启动状态：Windows 为当前用户 Run 条目，Linux 为 XDG autostart 条目，macOS 为登录项或 LaunchAgent。
- 设置页创建 `openAtLogin` 信号初始化自实际系统状态；开关切换时调用 `SetOpenAtLogin`，失败时用 `OpenAtLogin()` 回读恢复开关并 Toast 提示。
- README 同步补充开机自启说明。

## 完成标准

- 设置中心偏好设置中出现「开机自启」开关，可切换并跨重启保留实际系统启动项状态。
- 失败场景不会留下错误开关状态，并给出错误提示。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test ./...` 通过。
