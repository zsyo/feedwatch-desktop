# 安装器关闭应用时主动退出而非隐藏到托盘

## 目标

安装包在替换文件前请求结束正在运行的 FeedWatch 时，应用应立即走正常退出流程，不再隐藏到托盘导致安装器等待 10 秒后强杀进程。

## 方案

- mygo 生成的 NSIS 安装包通过 `Process.CloseMainWindow()` 发送 WM_CLOSE，对应 `CloseEvent.Quitting == false`；当前 `main.go` 会 `PreventDefault()` 并 `Hide()`，进程留在托盘，安装器的 `WaitForExit` 只能等满 10 秒后 `Stop-Process -Force`。
- 在 `internal/app` 新增 `InstallerClosingProcess()`：Windows 上用 `CreateToolhelp32Snapshot` 枚举进程，先识别安装器进程（`feedwatch-setup*.exe`）及位于当前可执行文件目录的 NSIS 卸载器（`unins*.exe`），再寻找由这些安装器直接启动的 `powershell.exe` 子进程；返回安装器名称便于日志诊断，其他平台返回空。纯匹配逻辑抽成 `isInstallerProcess` / `isInstallerCloser` 便于测试。
- 初次实现只在 `OnClose` 检测，实测无效：窗口隐藏到托盘时 `.NET Process.CloseMainWindow()` 取不到可见主窗口句柄，根本不会发送 WM_CLOSE，应用收不到关闭事件，安装器仍等满 10 秒后强杀。
- 第二次实现改为巡检「有安装器进程」，实测引入误判：同时打开多个安装器时，用户点 X 关闭可见窗口也会被判定为安装器触发而直接退出。WM_CLOSE 本身无法区分用户点击和安装器发送（消息无发送者信息）。
- 第三次实测发现无感跳过「是否结束进程」确认框：NSIS 会先以 `MYGO_APP_CHECK=1` 运行一次 `close-app.ps1` 判断是否要询问，若应用在这次检查前就退出，安装器认为没有运行中的进程，跳过弹窗。
- 第四次排查发现偶尔仍跳过确认框：巡检中「helper 持续超过 2 秒即视为错过第一轮检查」的超时兜底误判了慢速第一轮 `Get-CimInstance Win32_Process` 查询（实测正常检查耗时 1.2~2.1 秒），应用提前退出导致安装器检查时看不到进程。
- 最终方案：mygo 的 NSIS 在 `CloseApp` 阶段必然同步运行 `close-app.ps1` 的 PowerShell 子进程，且该进程由安装器直接创建（父进程 PID 为安装器）。`main.go` 的 150ms 巡检跟踪该子进程的三阶段状态：首次出现（检查阶段，不退出）→ 消失（等待用户确认）→ 再次出现（用户已确认，退出）；不再用超时猜测检查是否结束；安装器进程消失时重置状态。窗口可见时由 `OnClose` 兜底：第一轮 `MYGO_APP_CHECK` 检查从不发送 WM_CLOSE，因此收到 WM_CLOSE 且 helper 存在即为用户确认后的第二轮，直接退出。巡检与 `OnClose` 共用 `sync.Once` 调用 `mygo.App.Quit()`，并保留 `close requested` 与检查阶段调试日志。多个安装器只停在向导界面时没有该子进程，用户点 X 仍隐藏到托盘。
- `go.mod` 将 `golang.org/x/sys` 提升为直接依赖（Windows API 调用所需）。
- 增加 `isInstallerProcess` / `isInstallerCloser` 单元测试，覆盖安装器名称、卸载器路径、PowerShell 父进程与误判场景。

## 完成标准

- 安装/卸载时先出现「是否结束进程」确认框，用户确认后应用正常退出，`latest.log` 出现安装器退出日志与 `app stopping` / `app stopped`，安装器无需等待 10 秒强杀。
- 用户点击窗口 X 或常规关闭仍隐藏到托盘，进程常驻。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过，改动本地提交。
