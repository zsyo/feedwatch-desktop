# 恢复上次窗口大小、位置与所在屏幕

## 目标

启动时不再固定为 920x640 的默认窗口，恢复上一次退出时的窗口大小、位置以及所在显示器（含最大化状态）。

## 方案要点

- 使用 mygo 内置的 `WindowOptions.StateKey`：设为 `"main"`，由 mygo 在 `PathUserData/window-state.json` 中保存 `WindowState`（X/Y、Width/Height、PixelX/PixelY/PixelWidth/PixelHeight、Maximized、FullScreen）。
- Windows 后端在恢复时依据像素坐标匹配已连接的显示器并处理不同 DPI 缩放；显示器已断开时保留大小并居中到主屏。
- 不需要自建存储或 exit hook：mygo 在窗口移动/缩放稳定后捕获状态，并在窗口关闭及应用退出时写入。
- 主窗口隐藏到托盘后复用同一窗口，不重建，因此 `StateKey` 在托盘显示/隐藏过程中不会丢失状态。

## 完成标准

- `internal/ui/window.go` 的 `NewMainWindow` 设置 `StateKey: "main"`。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
- 用户构建验证：调整窗口大小、移动到副屏、最大化后退出再启动，窗口恢复到上次状态。
