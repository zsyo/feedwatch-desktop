# 适配 mygo beta.20 安装器退出信号并移除进程巡检 workaround

## 背景

mygo `v1.0.0-beta.20` 通过 PR #5031（基于 #4796、#5036，见 issue #5134）修复了 NSIS 安装器与「关闭隐藏到托盘」应用的协作问题：

- `MYGO_APP_CHECK=1` 检查阶段只以 `WM_ENDSESSION(0, 0)` 探测提权进程，不要求应用退出。
- 用户确认后（或 `/S` 静默安装），`EndAppSession` 向隐藏的 `MyGoApp` 窗口发送 `WM_ENDSESSION(wParam=1, lParam=ENDSESSION_CLOSEAPP)`，MyGo 忽略 `PreventDefault()`，同步执行 `OnBeforeQuit`、`OnClose`（`e.Quitting == true`）、`OnWillQuit`、`OnQuit` 并干净退出。

本项目 `go.mod` 的 `tool github.com/egoist/mygo/cmd/mygo` 已固定为 beta.20，旧 workaround 已多余且每 150ms 快照一次进程列表。

## 方案要点

- `main.go`：删除 150ms 巡检 goroutine、`quitOnce`/`quitForInstaller` 以及 `OnClose` 中的 `InstallerClosingProcess()` 判断；`OnClose` 简化为标准写法 `if !e.Quitting { e.PreventDefault(); win.Hide() }`，并更新注释说明 beta.20 的 `WM_ENDSESSION(ENDSESSION_CLOSEAPP)` 行为。
- 删除 `internal/app/installer.go`、`installer_other.go`、`installer_windows.go` 及 `update_test.go` 中 `TestIsInstallerProcess`、`TestIsInstallerCloser`。
- `notify_windows.go` 仍使用 `snapshotProcesses`、`processImagePath`、`systemProcess`，将其移入该文件；`golang.org/x/sys` 仍为直接依赖，不改动 `go.mod`。

## 完成标准

- `gofmt -l` 无新增输出，`go fix --diff ./...` 无输出，`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
- 桌面中英文 issue 文档中的「已确认由 mygo 修复」小节与本改动一致（已提前更新）。
