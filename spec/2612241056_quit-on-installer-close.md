# 安装器关闭应用时主动退出而非隐藏到托盘

## 目标

安装包在替换文件前请求结束正在运行的 FeedWatch 时，应用应立即走正常退出流程，不再隐藏到托盘导致安装器等待 10 秒后强杀进程。

## 方案

- mygo 生成的 NSIS 安装包通过 `Process.CloseMainWindow()` 发送 WM_CLOSE，对应 `CloseEvent.Quitting == false`；当前 `main.go` 会 `PreventDefault()` 并 `Hide()`，进程留在托盘，安装器的 `WaitForExit` 只能等满 10 秒后 `Stop-Process -Force`。
- 在 `internal/app` 新增 `InstallerRunning()`：Windows 上用 `CreateToolhelp32Snapshot` 枚举进程，识别安装器进程（`feedwatch-setup*.exe`）以及位于当前可执行文件目录的 NSIS 卸载器（`unins*.exe`）；其他平台返回 false。纯匹配逻辑抽成 `isInstallerProcess` 便于测试。
- `main.go` 的 `OnClose`：非 `Quitting` 时先检测 `InstallerRunning()`，若为真则记录 Info 日志并 `e.PreventDefault()` 后调用 `mygo.App.Quit()`，让 mygo 的退出序列（`Quitting: true`）正常关闭窗口、取消 watcher、落盘日志并退出；否则保持原来的隐藏到托盘行为。
- `go.mod` 将 `golang.org/x/sys` 提升为直接依赖（Windows API 调用所需）。
- 增加 `isInstallerProcess` 单元测试，覆盖安装器名称、卸载器路径与误判场景。

## 完成标准

- 安装/卸载触发 WM_CLOSE 时应用正常退出，`latest.log` 出现安装器退出日志与 `app stopping` / `app stopped`，安装器无需等待 10 秒强杀。
- 用户点击窗口 X 或常规关闭仍隐藏到托盘，进程常驻。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过，改动本地提交。
